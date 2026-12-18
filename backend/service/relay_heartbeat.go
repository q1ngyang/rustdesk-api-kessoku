package service

import (
	"context"
	"strings"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
	sc "github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"gorm.io/gorm"
)

// RelayHeartbeat is a local projection. It is deliberately outside the
// Starry Control wire contract and never used for routing or admission.
type RelayHeartbeat struct {
	Name       string     `json:"name"`
	NodeID     string     `json:"node_id"`
	LastSeen   *time.Time `json:"last_seen"`
	Fresh      bool       `json:"fresh"`
	Online     bool       `json:"online"`
	generation uint64
	process    string
}

func attachHeartbeats(ctx context.Context, db *gorm.DB, center string, inv *sc.RelayInventory, now time.Time) (map[string]RelayHeartbeat, error) {
	if db == nil || center == "" || len(inv.Relays) == 0 {
		return nil, nil
	}
	var nodes []fleet.Node
	err := db.WithContext(ctx).Select("id", "generation", "address", "name", "version", "online", "last_seen", "sample", "max_sessions", "draining").
		Where("center_id = ? AND state = ? AND deleted_at IS NULL", center, "active").Find(&nodes).Error
	if err != nil {
		return nil, err
	}
	return mergeHeartbeats(inv, nodes, now), nil
}

func mergeHeartbeats(inv *sc.RelayInventory, nodes []fleet.Node, now time.Time) map[string]RelayHeartbeat {
	// v1 supplies host:port, not the managed node ID. Never join on a
	// hostname alone (a single host may have multiple relay processes).
	byAddress := make(map[string]*fleet.Node, len(nodes))
	for i := range nodes {
		addr := strings.ToLower(nodes[i].Address)
		if _, seen := byAddress[addr]; seen {
			byAddress[addr] = nil
			continue
		}
		byAddress[addr] = &nodes[i]
	}
	result := make(map[string]RelayHeartbeat)
	for i := range inv.Relays {
		r := &inv.Relays[i]
		n := byAddress[strings.ToLower(r.ID)]
		w := &r.WebSocket
		if n == nil || r.ID == "" || w.TelemetrySchema != nil {
			continue
		}
		fresh := n.LastSeen != nil && !n.LastSeen.After(now) && now.Sub(*n.LastSeen) < fleetstats.HeartbeatTTL
		h := RelayHeartbeat{Name: n.Name, NodeID: n.ID, LastSeen: n.LastSeen, Fresh: fresh, Online: n.Online && n.Sample.Online, generation: n.Generation}
		if r.Version == "" {
			r.Version = n.Version
		}
		if !fresh || !h.Online || (w.Stale != nil && *w.Stale) {
			w.ActiveSessions = nil
			w.BandwidthBPS = nil
			if !fresh {
				expired := true
				w.Stale = &expired
			}
		} else {
			h.process = n.Sample.ProcessID
			w.ActiveSessions = &n.Sample.Sessions
			w.BandwidthBPS = &n.Sample.BandwidthBPS
			if n.MaxSessions > 0 {
				w.CapacitySessions = &n.MaxSessions
			}
			if n.Draining {
				w.Draining = &n.Draining
			}
		}
		result[r.ID] = h
	}
	return result
}
