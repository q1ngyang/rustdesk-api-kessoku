package service

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model/custom_types"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"gorm.io/gorm"
)

// Use the same narrow action scope for the operations feed and its retention policy.
func controlAuditScope(tx *gorm.DB) *gorm.DB {
	return tx.Where("target_type = ? OR (target_type = ? AND action IN ?)", "starry_instance", "peer", []string{"peer.access.block", "peer.access.allow"})
}

// Select page keys before loading details. Fleet receipts and administrative
// intents have independent ID sequences and may share the same timestamp.
func (s *StarryControlService) operationPage(db *gorm.DB, page, size uint, dates CreatedAtRange, source, instance string) (*model.AdminAuditEventList, error) {
	if source != "" && source != "starry" && source != "relay" && source != "kessoku" {
		return nil, starrycontrol.ErrRequestInvalid
	}
	centers := map[string]string{}
	for _, i := range s.config.Instances {
		if i.Enabled && i.ExpectedInstanceID != "" && (instance == "" || instance == i.ID) {
			centers[i.ExpectedInstanceID] = i.ID
		}
	}
	if instance != "" {
		if _, ok := s.instances[instance]; !ok {
			return nil, starrycontrol.ErrInstanceNotFound
		}
	}
	// Keep the local system records separate from calls to the Starry Agent.
	admin := dates.Apply(controlAuditScope(db.Model(&model.AdminAuditEvent{})))
	if instance != "" {
		admin = admin.Where("target_id IN ? OR target_type = ?", []string{instance, "*"}, "peer")
	}
	admin = admin.Select("id, created_at AS occurred, CASE WHEN action = 'server_control.relays.read' THEN 'relay' WHEN target_type = 'peer' OR target_id = '*' OR action LIKE 'server_control.logs.%' THEN 'kessoku' ELSE 'starry' END AS component, 0 AS is_event")
	q := db.Table("(?) AS feed", admin)
	if len(centers) > 0 {
		ids := make([]string, 0, len(centers))
		for k := range centers {
			ids = append(ids, k)
		}
		events := db.Model(&fleet.Event{}).Where("center_id IN ?", ids)
		if dates.From != nil {
			events = events.Where("at >= ?", *dates.From)
		}
		if dates.To != nil {
			events = events.Where("at < ?", *dates.To)
		}
		events = events.Select("id, at AS occurred, CASE WHEN node_id = '' THEN 'starry' ELSE 'relay' END AS component, 1 AS is_event")
		q = db.Table("(? UNION ALL ?) AS feed", admin, events)
	}
	if source != "" {
		q = q.Where("component = ?", source)
	}
	result := &model.AdminAuditEventList{Events: []model.AdminAuditEvent{}, Pagination: model.Pagination{Page: int64(page), PageSize: int64(size)}}
	if err := q.Session(&gorm.Session{}).Count(&result.Total).Error; err != nil {
		return nil, err
	}
	var keys []struct {
		ID        uint64
		Component string
		IsEvent   int
	}
	if err := q.Select("id, component, is_event").Order("occurred DESC, is_event DESC, id DESC").Scopes(Paginate(page, size)).Scan(&keys).Error; err != nil {
		return nil, err
	}
	var ids [2][]uint64
	for _, k := range keys {
		ids[k.IsEvent] = append(ids[k.IsEvent], k.ID)
	}
	entries := [2]map[uint64]model.AdminAuditEvent{{}, {}}
	var users []uint
	if len(ids[0]) > 0 {
		var records []model.AdminAuditEvent
		if err := db.Where("id IN ?", ids[0]).Find(&records).Error; err != nil {
			return nil, err
		}
		for _, r := range records {
			if r.TargetType == "peer" {
				var details struct {
					DeviceID string `json:"device_id"`
				}
				if json.Unmarshal([]byte(r.Metadata), &details) == nil {
					r.TargetName = details.DeviceID
				}
			}
			entries[0][uint64(r.Id)] = r
			users = append(users, r.ActorUserID)
		}
	}
	if len(ids[1]) > 0 {
		var records []fleet.Event
		if err := db.Where("id IN ?", ids[1]).Find(&records).Error; err != nil {
			return nil, err
		}
		var nodeIDs []string
		for _, r := range records {
			if r.NodeID != "" {
				nodeIDs = append(nodeIDs, r.NodeID)
			}
		}
		var nodes []fleet.Node
		if len(nodeIDs) > 0 {
			if err := db.Select("id,name,center_id").Where("id IN ?", nodeIDs).Find(&nodes).Error; err != nil {
				return nil, err
			}
		}
		for _, r := range records {
			e := model.AdminAuditEvent{ActorUserID: r.Actor, TargetType: "fleet", TargetID: centers[r.CenterID], Action: "fleet." + r.Kind, Result: "recorded", Metadata: custom_types.AutoJson("{}")}
			e.Id = uint(r.ID)
			e.CreatedAt = custom_types.AutoTime(r.At)
			e.UpdatedAt = e.CreatedAt
			if r.NodeID != "" {
				e.TargetName = r.NodeID
				for _, n := range nodes {
					if n.ID == r.NodeID && n.CenterID == r.CenterID && n.Name != "" {
						e.TargetName = n.Name
						break
					}
				}
			}
			if r.Alert {
				e.Result = "warning"
			}
			if strings.HasSuffix(r.Kind, "_confirmed") || r.Kind == "activated" || r.Kind == "rollout_complete" {
				e.Result = "success"
			}
			if strings.HasSuffix(r.Kind, "_failed") || r.Kind == "expired" {
				e.Result = "failed"
			}
			entries[1][r.ID] = e
			users = append(users, r.Actor)
		}
	}
	names := map[uint]string{}
	if len(users) > 0 {
		var rows []model.User
		if err := db.Select("id,username").Where("id IN ?", users).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, u := range rows {
			names[u.Id] = u.Username
		}
	}
	for _, k := range keys {
		e, ok := entries[k.IsEvent][k.ID]
		if !ok {
			continue
		}
		e.ActorUsername = names[e.ActorUserID]
		e.Component = k.Component
		result.Events = append(result.Events, e)
	}
	return result, nil
}

func (s *StarryControlService) relaySources(instance string) ([]ControlLogSource, error) {
	var out []ControlLogSource
	for _, i := range s.config.Instances {
		if i.ID != instance || !i.Enabled || !i.FleetEnabled || i.ExpectedInstanceID == "" {
			continue
		}
		var nodes []fleet.Node
		if err := DB.Select("id,name,features").Where("center_id = ? AND state = ?", i.ExpectedInstanceID, "active").Order("name,id").Find(&nodes).Error; err != nil {
			return nil, err
		}
		for _, node := range nodes {
			if slices.Contains(node.Features, "logs") {
				out = append(out, ControlLogSource{ID: "relay:" + node.ID, Label: node.Name, Component: "relay", InstanceID: instance})
			}
		}
	}
	if len(out) > 0 {
		var ids []string
		for _, r := range out {
			ids = append(ids, strings.TrimPrefix(r.ID, "relay:"))
		}
		var snapshots []fleet.Log
		if err := DB.Select("node_id,at").Where("node_id IN ? AND at > ?", ids, time.Now().Add(-24*time.Hour)).Find(&snapshots).Error; err != nil {
			return nil, err
		}
		for _, snap := range snapshots {
			for j, r := range out {
				if r.ID == "relay:"+snap.NodeID {
					out[j].Available = true
					out[j].SampledAt = snap.At.UTC().Format(time.RFC3339)
				}
			}
		}
	}
	return out, nil
}
func (s *StarryControlService) relayLog(instance, key string, limit int) (ControlLogResult, error) {
	sources, err := s.relaySources(instance)
	if err != nil {
		return ControlLogResult{}, err
	}
	for _, src := range sources {
		if src.ID != key {
			continue
		}
		var snap fleet.Log
		if err := DB.Where("node_id = ? AND at > ?", strings.TrimPrefix(key, "relay:"), time.Now().Add(-24*time.Hour)).Limit(1).Find(&snap).Error; err != nil {
			return ControlLogResult{}, err
		}
		out := ControlLogResult{Source: src, Entries: []ControlLogEntry{}}
		if limit > 0 && len(snap.Lines) > limit {
			snap.Lines = snap.Lines[len(snap.Lines)-limit:]
			out.Truncated = true
		}
		for i, line := range snap.Lines {
			line = redactLogLine(line)
			out.Entries = append(out.Entries, ControlLogEntry{Sequence: i + 1, Text: line, Level: detectLogLevel(line)})
		}
		return out, nil
	}
	return ControlLogResult{}, starrycontrol.ErrRequestInvalid
}
