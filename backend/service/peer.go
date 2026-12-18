package service

import (
	"context"
	"errors"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/utils"
	"gorm.io/gorm"
)

var ErrPeerIdentityConflict = errors.New("peer identity conflicts with an existing device")
var ErrPeerIdentityUnverified = errors.New("peer identity is not verified")

const PeerSysinfoRefreshInterval = 24 * time.Hour

// NetworkPeerVerifier checks an ID/UUID pair against the Starry rendezvous
// registry. Public client-report endpoints must not create arbitrary peers
// without either this proof or a currently active native-client login.
type NetworkPeerVerifier interface {
	VerifyPeerIdentity(context.Context, string, string) (bool, error)
}

type NetworkActivationVerifier interface {
	VerifyPeerActivation(context.Context, string, string, uint64, string, []string) (bool, error)
}

type PeerService struct {
}

// FindById 根据id查找
func (ps *PeerService) FindById(id string) *model.Peer {
	p := &model.Peer{}
	DB.Where("id = ?", utils.NormalizeRustDeskID(id)).First(p)
	return p
}

func (ps *PeerService) FindByIdentity(id, uuid string) *model.Peer {
	p := &model.Peer{}
	DB.Where("id = ? AND uuid = ?", utils.NormalizeRustDeskID(id), uuid).First(p)
	return p
}

func (ps *PeerService) FindByUserIdAndId(userID uint, id string) *model.Peer {
	p := &model.Peer{}
	DB.Where("user_id = ? and id = ?", userID, utils.NormalizeRustDeskID(id)).First(p)
	return p
}
func (ps *PeerService) FindByUuid(uuid string) *model.Peer {
	p := &model.Peer{}
	DB.Where("uuid = ?", uuid).First(p)
	return p
}
func (ps *PeerService) InfoByRowId(id uint) *model.Peer {
	p := &model.Peer{}
	DB.Where("row_id = ?", id).First(p)
	p.Online = ps.IsOnlineAt(p, time.Now().Unix())
	return p
}

// FindByUserIdAndUuid 根据用户id和uuid查找peer
func (ps *PeerService) FindByUserIdAndUuid(uuid string, userId uint) *model.Peer {
	p := &model.Peer{}
	DB.Where("uuid = ? and user_id = ?", uuid, userId).First(p)
	return p
}

// ResolveReportIdentity authorizes a public RustDesk client report and returns
// the canonical peer row. Existing exact identities are cheap; missing or
// changed identities require an active native login or Starry registry proof.
func (ps *PeerService) ResolveReportIdentity(ctx context.Context, deviceID, uuid string) (*model.Peer, error) {
	deviceID = utils.NormalizeRustDeskID(deviceID)
	if deviceID == "" || uuid == "" {
		return nil, ErrPeerIdentityUnverified
	}
	exact := ps.FindByIdentity(deviceID, uuid)
	if exact.RowId > 0 {
		return exact, nil
	}
	peer := ps.FindById(deviceID)

	now := time.Now().Unix()
	userID := uint(0)
	if AllService != nil {
		userID = AllService.UserService.FindActiveNativeUserID(uuid, deviceID, now)
	}
	// A login is enough to create a missing identity or safely fill an ID-only
	// administrator placeholder. It cannot overwrite a conflicting UUID.
	if userID > 0 && (peer.RowId == 0 || peer.Uuid == "") {
		if err := ps.BindLoginIdentity(deviceID, uuid, userID); err == nil {
			resolved := ps.FindByIdentity(deviceID, uuid)
			if resolved.RowId > 0 && resolved.Uuid == uuid && resolved.UserId == userID {
				return resolved, nil
			}
		}
	}

	if AllService == nil || AllService.NetworkPeerVerifier == nil {
		return nil, ErrPeerIdentityUnverified
	}
	verified, err := AllService.NetworkPeerVerifier.VerifyPeerIdentity(ctx, deviceID, uuid)
	if err != nil || !verified {
		return nil, ErrPeerIdentityUnverified
	}
	if err := ps.BindRegistryIdentity(deviceID, uuid, userID); err != nil {
		return nil, err
	}
	resolved := ps.FindByIdentity(deviceID, uuid)
	if resolved.RowId == 0 || resolved.Uuid != uuid {
		return nil, ErrPeerIdentityUnverified
	}
	return resolved, nil
}

// BindLoginIdentity creates or claims the minimal peer identity established by
// an authenticated native-client login. System information is deliberately
// filled by /api/sysinfo later; an existing non-empty, different UUID is never
// overwritten by login metadata.
func (ps *PeerService) BindLoginIdentity(deviceID, uuid string, userID uint) error {
	deviceID = utils.NormalizeRustDeskID(deviceID)
	if deviceID == "" || uuid == "" || userID == 0 {
		return nil
	}
	return ps.bindIdentity(deviceID, uuid, userID, model.PeerIdentitySourceLogin)
}

// Cloned operating systems can legitimately share a machine UUID. Only
// the verified device ID and UUID together identify a row. In particular
// a different ID must never inherit aliases, management scopes or blocks.
func (ps *PeerService) BindRegistryIdentity(deviceID, uuid string, userID uint) error {
	deviceID = utils.NormalizeRustDeskID(deviceID)
	if deviceID == "" || uuid == "" {
		return ErrPeerIdentityUnverified
	}
	return ps.bindIdentity(deviceID, uuid, userID, model.PeerIdentitySourceStarry)
}

func (ps *PeerService) bindIdentity(deviceID, uuid string, userID uint, source string) error {
	now := time.Now().Unix()
	return DB.Transaction(func(tx *gorm.DB) error {
		var peers []model.Peer
		if err := tx.Where("id = ?", deviceID).Limit(2).Find(&peers).Error; err != nil {
			return err
		}
		if len(peers) == 0 {
			return tx.Create(&model.Peer{Id: deviceID, Uuid: uuid, UserId: userID, IdentitySource: source, IdentityVerifiedAt: now}).Error
		}
		p := peers[0]
		if len(peers) != 1 || p.Uuid != "" && p.Uuid != uuid || p.UserId != 0 && userID != 0 && p.UserId != userID {
			return ErrPeerIdentityConflict
		}
		updates := map[string]any{"uuid": uuid, "identity_source": source, "identity_verified_at": now}
		if userID > 0 {
			updates["user_id"] = userID
		}
		if p.IdentitySource == model.PeerIdentitySourceStarry {
			updates["identity_source"] = p.IdentitySource
		}
		return tx.Model(&p).Where("id = ? AND uuid = ? AND user_id = ?", p.Id, p.Uuid, p.UserId).Updates(updates).Error
	})
}

// StoreSysinfo atomically replaces every dynamic inventory field, including
// empty values, and refreshes matching address-book metadata. Map updates are
// intentional: GORM struct updates skip zero values and would leave stale data.
func (ps *PeerService) StoreSysinfo(report *model.Peer, clientIP string, now int64) error {
	if report == nil {
		return ErrPeerIdentityUnverified
	}
	report.Id = utils.NormalizeRustDeskID(report.Id)
	return DB.Transaction(func(tx *gorm.DB) error {
		current := &model.Peer{}
		if err := tx.Where("id = ? AND uuid = ?", report.Id, report.Uuid).First(current).Error; err != nil {
			return err
		}
		updates := map[string]interface{}{
			"cpu": report.Cpu, "hostname": report.Hostname, "memory": report.Memory,
			"os": report.Os, "username": report.Username, "version": report.Version,
			"last_sysinfo_time": now, "last_online_time": now, "last_online_ip": clientIP,
		}
		result := tx.Model(&model.Peer{}).Where("row_id = ? AND uuid = ?", current.RowId, report.Uuid).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrPeerIdentityConflict
		}
		platform := ""
		if AllService != nil {
			platform = AllService.AddressBookService.PlatformFromOs(report.Os)
		}
		return tx.Model(&model.AddressBook{}).Where("id = ?", report.Id).Updates(map[string]interface{}{
			"username": report.Username, "hostname": report.Hostname, "platform": platform,
		}).Error
	})
}

func (ps *PeerService) UpdatePresence(peer *model.Peer, clientIP string, now int64) error {
	if peer == nil || peer.RowId == 0 {
		return ErrPeerIdentityUnverified
	}
	return DB.Model(&model.Peer{}).Where("row_id = ? AND uuid = ?", peer.RowId, peer.Uuid).
		Updates(map[string]interface{}{"last_online_time": now, "last_online_ip": clientIP}).Error
}

func (ps *PeerService) NeedsSysinfoRefresh(peer *model.Peer, now int64) bool {
	return peer == nil || peer.LastSysinfoTime <= 0 || now-peer.LastSysinfoTime >= int64(PeerSysinfoRefreshInterval/time.Second)
}

// UuidBindUserId is retained for callers outside the native login controller.
func (ps *PeerService) UuidBindUserId(deviceID, uuid string, userID uint) {
	_ = ps.BindLoginIdentity(deviceID, uuid, userID)
}

// UuidUnbindUserId 解绑用户id, 用于用户注销
func (ps *PeerService) UuidUnbindUserId(uuid string, userId uint) {
	peer := ps.FindByUserIdAndUuid(uuid, userId)
	if peer.RowId > 0 {
		DB.Model(peer).Update("user_id", 0)
	}
}

// EraseUserId 清除用户id, 用于用户删除
func (ps *PeerService) EraseUserId(userId uint) error {
	return DB.Model(&model.Peer{}).Where("user_id = ?", userId).Update("user_id", 0).Error
}

// ListByUserIds 根据用户id取列表
func (ps *PeerService) ListByUserIds(userIds []uint, page, pageSize uint) (res *model.PeerList) {
	res = &model.PeerList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Peer{})
	tx.Where("user_id in (?)", userIds)
	tx.Count(&res.Total)
	tx.Order("row_id ASC").Scopes(Paginate(page, pageSize)).Find(&res.Peers)
	ps.populateOnline(res.Peers, time.Now().Unix())
	return
}

func (ps *PeerService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.PeerList) {
	res = &model.PeerList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Peer{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Order("row_id ASC").Scopes(Paginate(page, pageSize)).Find(&res.Peers)
	ps.populateOnline(res.Peers, time.Now().Unix())
	return
}

// ListFilterByUserId 根据用户id过滤Peer列表
func (ps *PeerService) ListFilterByUserId(page, pageSize uint, where func(tx *gorm.DB), userId uint) (res *model.PeerList) {
	userWhere := func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
		// 如果还有额外的筛选条件，执行它
		if where != nil {
			where(tx)
		}
	}
	return ps.List(page, pageSize, userWhere)
}

// Create 创建
func (ps *PeerService) Create(u *model.Peer) error {
	u.Id = utils.NormalizeRustDeskID(u.Id)
	if u.IdentitySource == "" {
		u.IdentitySource = model.PeerIdentitySourceManual
	}
	res := DB.Create(u).Error
	return res
}

func (ps *PeerService) Delete(u *model.Peer) error {
	if u == nil || u.RowId == 0 {
		return ErrPeerIdentityUnverified
	}
	return ps.BatchDelete([]uint{u.RowId})
}

func (ps *PeerService) BatchDelete(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var peers []model.Peer
		if err := tx.Where("row_id IN ?", ids).Find(&peers).Error; err != nil {
			return err
		}
		for _, p := range peers {
			if p.NetworkBlocked || p.NetworkPending {
				return ErrPeerIdentityConflict
			}
		}
		if err := AllService.AdminScopeService.RemoveResourceScopes(tx, model.AdminScopeTypePeer, ids); err != nil {
			return err
		}
		if err := tx.Where("peer_row_id IN ?", ids).Delete(&model.PeerPresenceLease{}).Error; err != nil {
			return err
		}
		deleted := tx.Where("row_id IN ? AND network_blocked = ? AND network_pending = ?", ids, false, false).Delete(&model.Peer{})
		if deleted.Error != nil {
			return deleted.Error
		}
		if int(deleted.RowsAffected) != len(peers) {
			return ErrPeerIdentityConflict
		}
		for _, p := range peers {
			if p.Uuid == "" {
				continue
			}
			if err := tx.Model(&model.UserToken{}).Where("device_id = ? AND device_uuid = ? AND revoked_at IS NULL", p.Id, p.Uuid).Updates(map[string]any{"revoked_at": time.Now().Unix(), "revoked_reason": "device_removed"}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// Update 更新
func (ps *PeerService) Update(u *model.Peer) error {
	if u.Id != "" {
		u.Id = utils.NormalizeRustDeskID(u.Id)
	}
	// Discovered identities are read-only. Renaming cannot redirect a future block.
	current := ps.InfoByRowId(u.RowId)
	if current.RowId == 0 {
		return ErrPeerIdentityUnverified
	}
	values := map[string]any{"alias": u.Alias, "group_id": u.GroupId}
	if current.IdentitySource == model.PeerIdentitySourceManual {
		if u.Id != "" {
			values["id"] = u.Id
		}
		values["hostname"], values["os"], values["username"], values["cpu"], values["memory"], values["version"] = u.Hostname, u.Os, u.Username, u.Cpu, u.Memory, u.Version
	} else if (u.Id != "" && current.Id != u.Id) || (u.Uuid != "" && current.Uuid != u.Uuid) {
		return ErrPeerIdentityConflict
	}
	return DB.Model(u).Where("identity_source = ?", current.IdentitySource).Updates(values).Error
}

func (ps *PeerService) populateOnline(peers []*model.Peer, now int64) {
	for _, peer := range peers {
		peer.Online = ps.IsOnlineAt(peer, now)
	}
}
