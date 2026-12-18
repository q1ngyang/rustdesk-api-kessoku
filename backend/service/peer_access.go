package service

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"gorm.io/gorm"
)

// Ownership may outlive a native login. Browser sessions on the account
// do not count as a device login.
func activePeerSession(now int64) *gorm.DB {
	return DB.Table("user_tokens t").Select("1").
		Joins("JOIN users u ON u.id = t.user_id AND u.auth_version = t.auth_version").
		Where("t.device_id = peers.id AND t.device_uuid = peers.uuid AND t.user_id = peers.user_id").
		Where("u.status = ? AND t.revoked_at IS NULL AND t.expired_at > ?", model.COMMON_STATUS_ENABLE, now).
		Where("t.client IN ?", []string{model.LoginLogClientNative, model.LoginLogClientApp})
}

func FilterPeerAccess(tx *gorm.DB, filter string) {
	session := activePeerSession(time.Now().Unix())
	tx.Select("peers.*, EXISTS (?) AS signed_in", session)
	switch filter {
	case "guest":
		tx.Where("peers.uuid <> '' AND peers.identity_source IN ? AND NOT EXISTS (?)", []string{model.PeerIdentitySourceStarry, model.PeerIdentitySourceLogin}, session)
	case "blocked":
		tx.Where("network_blocked = ? AND network_pending = ?", true, false)
	case "pending":
		tx.Where("network_pending = ?", true)
	}
}

func PresentPeerAccess(p *model.Peer) {
	if p.NetworkCenters != "" {
		_ = json.Unmarshal([]byte(p.NetworkCenters), &p.AccessResults)
	}
}

var ErrPeerAccessPending = errors.New("waiting for access confirmation")

func (s *StarryControlService) sendPeerAccess(ctx context.Context, in starrycontrol.PeerAccessInput, prior map[string]string) (map[string]string, bool) {
	s = s.live()
	statuses := map[string]string{}
	accepted, complete := false, true
	// A removed center may still hold a block. Never silently clear its record.
	for id, v := range prior {
		if v == "blocked" || v == "unavailable" || v == "disabled" {
			statuses[id] = "disabled"
		}
	}
	if s == nil {
		return statuses, false
	}
	for id, instance := range s.instances {
		if !instance.Enabled {
			continue
		}
		statuses[id] = "unavailable"
		provider, err := s.provider(id, false)
		if err != nil {
			continue
		}
		writer, ok := provider.(starrycontrol.PeerAccessProvider)
		if !ok {
			statuses[id] = "unsupported"
			continue
		}
		ctx2 := starrycontrol.WithRequestMetadata(ctx, starrycontrol.RequestMetadata{RequestID: uuid.NewString(), Service: true})
		result, err := writer.SetPeerAccess(ctx2, in)
		if err != nil {
			var pe *starrycontrol.ProviderError
			if errors.As(err, &pe) && pe.Code == "CAPABILITY_UNAVAILABLE" {
				statuses[id] = "unsupported"
			}
			continue
		}
		// The local routing alias (e.g. "local") is not the instance UUID.
		if result.InstanceID == "" || result.InstanceID != instance.expectedID {
			continue
		}
		if !result.Registered {
			statuses[id] = "absent"
			continue
		}
		if result.Blocked != in.Blocked {
			continue
		}
		accepted = true
		if result.Blocked {
			statuses[id] = "blocked"
		} else {
			statuses[id] = "allowed"
		}
	}
	for _, v := range statuses {
		if v != "blocked" && v != "allowed" && v != "absent" {
			complete = false
		}
	}
	return statuses, accepted && complete
}

// Commit intent before contacting the centers. A timeout or restart leaves
// an actionable pending row. The lease also serializes requests from replicas.
func (ps *PeerService) ChangeAccess(ctx context.Context, actor *model.User, requestID string, row uint, block bool) (p *model.Peer, err error) {
	if actor == nil || row == 0 || !AllService.AdminScopeService.CanManagePeer(actor, row) {
		return nil, ErrPeerIdentityUnverified
	}
	p = ps.InfoByRowId(row)
	if p.RowId == 0 || p.Id == "" || p.Uuid == "" || (p.IdentitySource != model.PeerIdentitySourceStarry && p.IdentitySource != model.PeerIdentitySourceLogin) {
		return nil, ErrPeerIdentityUnverified
	}
	PresentPeerAccess(p)
	action := "peer.access.allow"
	if block {
		action = "peer.access.block"
	}
	audit, err := beginSecurityAudit(ctx, actor.Id, requestID, action, "peer", strconv.FormatUint(uint64(row), 10), map[string]interface{}{"device_id": p.Id})
	if err != nil {
		return nil, err
	}
	defer finalizeSecurityAudit(audit, &err, "PEER_ACCESS_INCOMPLETE")
	now := time.Now().Unix()
	lease := now + 45
	update := DB.WithContext(ctx).Model(&model.Peer{}).Where("row_id = ? AND id = ? AND uuid = ? AND user_id = ? AND network_lease <= ?", p.RowId, p.Id, p.Uuid, p.UserId, now).Updates(map[string]any{"network_lease": lease, "network_pending": true, "network_desired": block})
	if update.Error != nil {
		return nil, update.Error
	}
	if update.RowsAffected != 1 {
		return nil, ErrPeerIdentityConflict
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	states, ok := AllService.StarryControlService.sendPeerAccess(bounded, starrycontrol.PeerAccessInput{ID: p.Id, UUID: p.Uuid, Blocked: block}, p.AccessResults)
	raw, _ := json.Marshal(states)
	values := map[string]any{"network_centers": string(raw), "network_pending": !ok, "network_lease": 0}
	if ok {
		values["network_blocked"] = block
	} else if !p.NetworkPending && !p.NetworkBlocked {
		// With no capable center and no prior block, no write can be in flight.
		// Report the failed attempt without indefinitely protecting a normal row.
		uncertain := false
		for _, status := range states {
			if status != "unsupported" && status != "absent" {
				uncertain = true
				break
			}
		}
		if !uncertain {
			values["network_pending"] = false
			values["network_desired"] = false
		}
	}
	update = DB.Model(&model.Peer{}).Where("row_id = ? AND network_lease = ?", row, lease).Updates(values)
	if update.Error != nil {
		return nil, update.Error
	}
	if update.RowsAffected != 1 {
		return nil, ErrPeerIdentityConflict
	}
	p = ps.InfoByRowId(row)
	PresentPeerAccess(p)
	if !ok {
		p.AccessIncomplete = true
		return p, ErrPeerAccessPending
	}
	return p, nil
}

// Read only on explicit inspection. Heartbeats and the policy change receipt
// do not say whether HBBS has accepted a new signalling route yet.
func (ps *PeerService) AccessState(ctx context.Context, actor *model.User, row uint) (map[string]starrycontrol.PeerState, error) {
	if actor == nil || row == 0 || !AllService.AdminScopeService.CanManagePeer(actor, row) {
		return nil, ErrPeerIdentityUnverified
	}
	p := ps.InfoByRowId(row)
	if p.RowId == 0 || p.Id == "" || p.Uuid == "" || (p.IdentitySource != model.PeerIdentitySourceStarry && p.IdentitySource != model.PeerIdentitySourceLogin) {
		return nil, ErrPeerIdentityUnverified
	}
	PresentPeerAccess(p)
	out := map[string]starrycontrol.PeerState{}
	for id, status := range p.AccessResults {
		if status == "blocked" || status == "disabled" || status == "unavailable" {
			out[id] = starrycontrol.PeerState{State: "disabled"}
		}
	}
	s := AllService.StarryControlService.live()
	if s == nil {
		return out, nil
	}
	bounded, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for id, inst := range s.instances {
		if !inst.Enabled {
			continue
		}
		out[id] = starrycontrol.PeerState{State: "unavailable"}
		provider, err := s.provider(id, false)
		if err != nil {
			continue
		}
		reader, ok := provider.(starrycontrol.PeerStateProvider)
		if !ok {
			out[id] = starrycontrol.PeerState{State: "unsupported"}
			continue
		}
		readCtx := starrycontrol.WithRequestMetadata(bounded, starrycontrol.RequestMetadata{RequestID: uuid.NewString(), Service: true})
		result, err := reader.PeerState(readCtx, p.Id, p.Uuid)
		if err != nil {
			var pe *starrycontrol.ProviderError
			if errors.As(err, &pe) && pe.Code == "CAPABILITY_UNAVAILABLE" {
				out[id] = starrycontrol.PeerState{State: "unsupported"}
			}
			continue
		}
		if result.InstanceID != "" && result.InstanceID == inst.expectedID {
			result.InstanceID = id
			out[id] = result
		}
	}
	return out, nil
}
