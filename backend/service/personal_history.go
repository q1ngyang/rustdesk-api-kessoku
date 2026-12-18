package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/utils"
	"gorm.io/gorm"
)

// RustDesk sends the remote IDs only after authentication, in a second
// report. Do not attribute a past session to whoever owns the device today.
func captureParticipants(tx *gorm.DB, r *model.AuditConn, started time.Time) error {
	if r.PeerId == "" || r.Client != "" {
		return nil
	}
	r.FromPeer = utils.NormalizeRustDeskID(r.FromPeer)
	if r.FromPeer == r.PeerId {
		return nil
	}
	var peers []model.Peer
	if err := tx.Select("id", "uuid", "hostname", "user_id", "last_online_ip").Where("id IN ?", []string{r.FromPeer, r.PeerId}).Find(&peers).Error; err != nil {
		return err
	}
	for _, p := range peers {
		if p.Uuid == "" || (p.Id == r.PeerId && p.Uuid != r.Uuid) {
			continue
		}
		if p.Id == r.PeerId && r.ControlledIP == "" {
			r.ControlledIP = p.LastOnlineIp
		}
		if p.UserId == 0 || r.FromPeer == "" {
			continue
		}
		// An administrator's assignment or a stale device binding is insufficient.
		id := activeNativeUserID(tx, p.Uuid, p.Id, time.Now().Unix(), started.Unix())
		if id == 0 || id != p.UserId {
			continue
		}
		var user model.User
		if err := tx.Select("username").Where("id = ?", id).Take(&user).Error; err != nil {
			return err
		}
		// The web client chooses an ephemeral numeric ID, which could also belong to a registered desktop.
		if p.Id == r.FromPeer && r.FromName != "Kessoku Web" {
			r.ControllerUsername = user.Username
			if r.Type == 0 {
				r.InitiatorID = id
				r.InitiatorDevice = p.Hostname
			}
		}
		if p.Id == r.PeerId {
			r.ControlledUsername = user.Username
			if r.Type == 0 {
				r.RecipientID = id
				r.RecipientDevice = p.Hostname
			}
		}
	}
	return nil
}

type PersonalConnection struct {
	ID       uint   `json:"id"`
	Sent     bool   `json:"sent"`
	MyID     string `json:"my_id"`
	MyDevice string `json:"my_device"`
	RemoteID string `json:"remote_id"`
	Alias    string `json:"alias"`
	Started  int64  `json:"started"`
	Ended    int64  `json:"ended"`
	Saved    bool   `json:"saved"`
}
type HistoryQuery struct {
	Direction string `form:"direction" binding:"omitempty,oneof=sent received"`
	Search    string `form:"search" binding:"max=128"`
	From      string `form:"from"`
	Until     string `form:"until"`
	Page      int    `form:"page,default=1" binding:"min=1,max=1000000"`
	Size      int    `form:"page_size,default=20" binding:"min=1,max=100"`
}
type PersonalPage struct {
	List  []PersonalConnection `json:"list"`
	Total int64                `json:"total"`
}

var ErrHistoryRange = errors.New("invalid history filters")

func historyBase(tx *gorm.DB, uid uint) *gorm.DB {
	return tx.Model(&model.AuditConn{}).Where("client = ? AND type = 0 AND from_peer <> '' AND peer_id <> ''", "").Where("(initiator_id = ? OR recipient_id = ?)", uid, uid)
}

func PersonalHistory(ctx context.Context, uid uint, q HistoryQuery) (PersonalPage, error) {
	page := PersonalPage{List: []PersonalConnection{}}
	if uid == 0 || q.Page <= 0 || q.Size <= 0 || q.Size > 100 {
		return page, ErrHistoryRange
	}
	tx := historyBase(DB.WithContext(ctx), uid)
	switch q.Direction {
	case "sent":
		tx = tx.Where("initiator_id = ?", uid)
	case "received":
		tx = tx.Where("recipient_id = ?", uid)
	case "":
	default:
		return page, ErrHistoryRange
	}
	if q.From != "" || q.Until != "" {
		a, e1 := time.ParseInLocation(time.DateOnly, q.From, time.Local)
		b, e2 := time.ParseInLocation(time.DateOnly, q.Until, time.Local)
		if e1 != nil || e2 != nil || a.After(b) {
			return page, ErrHistoryRange
		}
		tx = tx.Where("created_at >= ? AND created_at < ?", a, b.AddDate(0, 0, 1))
	}
	if s := strings.TrimSpace(q.Search); s != "" {
		ids := "%" + utils.NormalizeRustDeskID(s) + "%"
		names := "%" + s + "%"
		matches := DB.WithContext(ctx).Model(&model.AddressBook{}).Select("id").Where("user_id = ? AND collection_id = 0 AND alias LIKE ?", uid, names)
		tx = tx.Where("(from_peer LIKE ? OR peer_id LIKE ? OR (initiator_id = ? AND (initiator_device LIKE ? OR peer_id IN (?))) OR (recipient_id = ? AND (recipient_device LIKE ? OR from_peer IN (?))))", ids, ids, uid, names, matches, uid, names, matches)
	}
	if err := tx.Count(&page.Total).Error; err != nil {
		return page, err
	}
	var raw []model.AuditConn
	if err := tx.Select("id", "from_peer", "peer_id", "initiator_id", "recipient_id", "initiator_device", "recipient_device", "created_at", "close_time").Order("created_at DESC, id DESC").Limit(q.Size).Offset((q.Page - 1) * q.Size).Find(&raw).Error; err != nil {
		return page, err
	}
	ids := make([]string, 0, len(raw))
	for _, r := range raw {
		v := PersonalConnection{ID: r.Id, Sent: r.InitiatorID == uid && q.Direction != "received", Started: time.Time(r.CreatedAt).Unix(), Ended: r.CloseTime}
		if v.Sent {
			v.MyID, v.MyDevice, v.RemoteID = r.FromPeer, r.InitiatorDevice, r.PeerId
		} else {
			v.MyID, v.MyDevice, v.RemoteID = r.PeerId, r.RecipientDevice, r.FromPeer
		}
		ids = append(ids, v.RemoteID)
		page.List = append(page.List, v)
	}
	aliases, err := personalAliases(ctx, uid, ids)
	if err != nil {
		return page, err
	}
	for i := range page.List {
		r := &page.List[i]
		r.Alias, r.Saved = aliases[r.RemoteID]
	}
	return page, nil
}

func personalAliases(ctx context.Context, uid uint, ids []string) (map[string]string, error) {
	result := map[string]string{}
	if len(ids) == 0 {
		return result, nil
	}
	var books []model.AddressBook
	if err := DB.WithContext(ctx).Select("id", "alias").Where("user_id = ? AND collection_id = 0 AND id IN ?", uid, ids).Find(&books).Error; err != nil {
		return nil, err
	}
	for _, b := range books {
		result[b.Id] = b.Alias
	}
	return result, nil
}

// A read-only projection of retained audits, not another copy of the user's
// address book. No credentials, inbound callers, or remote system details.
func RecentOutgoing(ctx context.Context, uid uint, currentID string) ([]string, error) {
	if uid == 0 {
		return nil, ErrHistoryRange
	}
	var ids []string
	q := historyBase(DB.WithContext(ctx), uid).Where("initiator_id = ?", uid)
	// A target on one computer can be the caller on another. Apply the
	// exclusion before the limit and only to the current client's projection.
	if currentID != "" {
		q = q.Where("peer_id <> ?", currentID)
	}
	err := q.Group("peer_id").Order("MAX(id) DESC").Limit(50).Pluck("peer_id", &ids).Error
	return ids, err
}

type RecentPeer struct {
	ID    string `json:"id"`
	Alias string `json:"alias"`
}

func RecentDevices(ctx context.Context, uid uint) ([]RecentPeer, error) {
	return RecentDevicesForClient(ctx, uid, "")
}

func RecentDevicesForClient(ctx context.Context, uid uint, currentID string) ([]RecentPeer, error) {
	ids, err := RecentOutgoing(ctx, uid, currentID)
	if err != nil {
		return nil, err
	}
	aliases, err := personalAliases(ctx, uid, ids)
	if err != nil {
		return nil, err
	}
	out := make([]RecentPeer, 0, len(ids))
	for _, id := range ids {
		out = append(out, RecentPeer{ID: id, Alias: aliases[id]})
	}
	return out, nil
}
func RecentSync(ctx context.Context, uid uint) bool {
	var row model.User
	return uid > 0 && DB.WithContext(ctx).Select("recent_sync_off").Where("id = ?", uid).Take(&row).Error == nil && !row.RecentSyncOff
}
func SetRecentSync(ctx context.Context, uid uint, enabled bool) error {
	if uid == 0 {
		return ErrHistoryRange
	}
	return DB.WithContext(ctx).Model(&model.User{}).Where("id = ?", uid).UpdateColumn("recent_sync_off", !enabled).Error
}
