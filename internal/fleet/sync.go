package fleet

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
	"gorm.io/gorm"
)

type Member struct {
	ID           string `json:"id"`
	Generation   uint64 `json:"generation"`
	Address      string `json:"address"`
	WSSURL       string `json:"wss_url"`
	PublicKey    string `json:"public_key"`
	Weight       int    `json:"weight"`
	Checking     bool   `json:"checking"`
	Available    bool   `json:"available"`
	Sessions     int    `json:"sessions"`
	BandwidthBPS uint64 `json:"bandwidth_bps"`
}
type Snapshot struct {
	CenterID     string   `json:"center_id"`
	Revision     uint64   `json:"revision"`
	SentAt       int64    `json:"sent_at"`
	LeaseSeconds int      `json:"lease_seconds"`
	Members      []Member `json:"members"`
	Geo          []Rule   `json:"geo"`
}
type Probe struct {
	ID         string  `json:"id"`
	Generation uint64  `json:"generation"`
	Checks     []Check `json:"checks"`
}
type Ack struct {
	CenterID  string  `json:"center_id"`
	Revision  uint64  `json:"revision"`
	Applied   bool    `json:"applied"`
	ServerKey string  `json:"server_key"`
	Probes    []Probe `json:"probes"`
}
type Syncer interface {
	SyncFleet(context.Context, Snapshot) (Ack, error)
}

func (h Hub) snapshot(at time.Time) (Center, Snapshot, error) {
	var center Center
	if e := h.DB.First(&center, "id = ?", h.CenterID).Error; e != nil {
		return center, Snapshot{}, e
	}
	var nodes []Node
	if e := h.DB.Where("center_id = ? AND state IN ?", h.CenterID, []string{"active", "checking"}).Order("id").Find(&nodes).Error; e != nil {
		return center, Snapshot{}, e
	}
	s := Snapshot{h.CenterID, center.Revision, at.UnixMilli(), 90, []Member{}, center.Geo}
	for _, n := range nodes {
		if n.State == "checking" && !n.LocalOK {
			continue
		}
		s.Members = append(s.Members, Member{ID: n.ID, Generation: n.Generation, Address: n.Address, WSSURL: n.WSSURL, PublicKey: n.PublicKey, Weight: n.Weight, Checking: n.State == "checking", Available: n.ready(at) && !n.Draining, Sessions: n.Sample.Sessions, BandwidthBPS: n.Sample.BandwidthBPS})
	}
	// Never hold the database transaction over a network call, or submit a
	// mix of an old revision and a new member set.
	var current Center
	if err := h.DB.First(&current, "id = ?", h.CenterID).Error; err != nil {
		return center, Snapshot{}, err
	}
	if current.Revision != s.Revision {
		return center, Snapshot{}, ErrConflict
	}

	return center, s, nil
}

func (h Hub) Sync(ctx context.Context, at time.Time, agent Syncer) error {
	center, s, e := h.snapshot(at)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil
	}
	if e != nil {
		return e
	}
	confirmed, spares := confirmAdmission(ctx, agent, center, s, at)
	var ack Ack
	var warnings []string
	if center.Routing == nil {
		ack, e = agent.SyncFleet(ctx, s)
	} else if a, ok := agent.(GeoAgent); ok {
		// A refresh of an acknowledged revision is bound to the same center,
		// server key and revision at both ends. It must not consume the read
		// budget, even if a busy operator is issuing many simulations.
		base := center.SyncedRevision
		if !center.RouteConfirmed || base != s.Revision || center.SyncError == "REVISION_CONFLICT" {
			var caps CapabilitiesV2
			caps, e = a.CapabilitiesV2(ctx)
			if e == nil {
				if !caps.SyncEnabled || caps.CenterID != h.CenterID || caps.Revision > s.Revision || caps.Revision < base || center.RouteConfirmed && caps.ActiveVersion != 2 || !slices.Contains(caps.Versions, 2) {
					e = &GeoError{409, "REVISION_CONFLICT", "/base_revision", false}
				}
				base = caps.Revision
			}
		}
		if e == nil {
			var response AckV2
			response, e = a.SyncV2(ctx, s.routed(base, *center.Routing))
			if e == nil && (response.SentAt != s.SentAt || response.PolicyVersion != 2) {
				e = &GeoError{502, "FLEET_ACK_INVALID", "", false}
			}
			ack = response.Ack
			warnings = response.Warnings
		}
	} else {
		e = &GeoError{409, "FLEET_V2_DISABLED", "", false}
	}
	problem := ""
	key, err := base64.StdEncoding.Strict().DecodeString(ack.ServerKey)
	if e != nil {
		problem = "FLEET_AGENT_UNAVAILABLE"
		var geo *GeoError
		if errors.As(e, &geo) {
			problem = geo.Code
		}
	} else if ack.CenterID != h.CenterID || !ack.Applied || ack.Revision != s.Revision || err != nil || len(key) != 32 || len(ack.ServerKey) != 44 || center.ServerKey != "" && ack.ServerKey != center.ServerKey {
		problem = "FLEET_ACK_INVALID"
	}
	return h.update(at, 0, nil, func(c *change) error {
		if s.Revision != c.Revision || c.LastSync != nil && c.LastSync.After(at) {
			return ErrConflict
		}
		if problem != "" {
			if c.SyncError != problem {
				c.SyncError = problem
				return c.event("", "sync_failed", problem, true)
			}
			return nil
		}
		if c.SyncError != "" {
			if err := c.event("", "sync_restored", "centre synchronized", false); err != nil {
				return err
			}
		}
		c.SyncError = ""
		c.ServerKey = ack.ServerKey
		if c.Routing != nil {
			c.RouteConfirmed = true
			c.RouteWarnings = warnings
		}
		c.SyncedRevision = s.Revision
		if c.Rollout.needsAdmission() {
			c.Rollout.EligibleSpares = spares
			c.Rollout.AdmissionRevision = 0
			if confirmed {
				c.Rollout.AdmissionRevision = s.Revision
			}
		}
		c.LastSync = &c.now
		for _, probe := range ack.Probes {
			n, err := (Hub{c.db, c.ID}).Node(probe.ID)
			if err != nil || n.State != "checking" || !n.LocalOK || n.Generation != probe.Generation {
				return invalid("unexpected probe")
			}
			channels := []string{"native"}
			if slices.Contains(n.Features, "wss") {
				channels = append(channels, "wss")
			}
			checks, ok := review(channels, probe.Checks)
			n.Checks = slices.Clone(n.LocalChecks)
			for i, test := range n.Checks {
				for _, p := range checks {
					if test.Feature == p.Feature {
						n.Checks[i] = p
					}
				}
			}
			if !ok {
				if e := c.fail(&n); e != nil {
					return e
				}
			} else if n.Online && n.LastSeen != nil && at.Sub(*n.LastSeen) < fleetstats.HeartbeatTTL {
				n.State = "active"
				if c.Routing != nil {
					if c.Routing.Sites == nil {
						c.Routing.Sites = map[string]Site{}
					}
					if _, exists := c.Routing.Sites[n.ID]; !exists {
						c.Routing.Sites[n.ID] = regionSite(n.Region)
					}
				}
				n.CheckUntil = nil
				if e := c.event(n.ID, "activated", "node and centre checks passed", false); e != nil {
					return e
				}
			} else {
				continue
			}
			if e := c.db.Save(&n).Error; e != nil {
				return e
			}
			c.Revision++
		}
		return nil
	})
}
func (h Hub) Sweep(now time.Time, quota bool) error {
	return h.update(now, 0, nil, func(c *change) error {
		var nodes []Node
		if e := c.db.Where("center_id = ? AND state <> ?", c.ID, "deleted").Find(&nodes).Error; e != nil {
			return e
		}
		for i := range nodes {
			n := &nodes[i]
			changed := false
			if n.State == "pending" && n.CodeExpiry != nil && !n.CodeExpiry.After(now) {
				n.State = "failed"
				n.CodeHash = ""
				n.CodeExpiry = nil
				n.Checks = []Check{{Feature: "pair", Reason: "CODE_EXPIRED"}}
				if e := c.event(n.ID, "expired", "pairing code expired", false); e != nil {
					return e
				}
				changed = true
			}
			if n.State == "checking" && n.CheckUntil != nil && !n.CheckUntil.After(now) {
				n.Checks = append(n.Checks, Check{Feature: "pair", Reason: "CHECK_TIMEOUT"})
				if e := c.fail(n); e != nil {
					return e
				}
				changed = true
				c.Revision++
			}
			if n.MaintenanceUntil != nil && !n.MaintenanceUntil.After(now) {
				c.Revision++
				n.MaintenanceUntil = nil
				n.Draining = false
				changed = true
				if e := c.event(n.ID, "maintenance_ended", "verify admission on relay", !n.Online); e != nil {
					return e
				}
			}
			if n.LastSeen != nil && now.Sub(*n.LastSeen) >= fleetstats.HeartbeatTTL && (n.State == "active" || n.State == "checking") {
				if n.Online {
					if e := c.reach(n, false); e != nil {
						return e
					}
					changed = true
				}
				// Missing heartbeats reduce coverage. Only explicit offline
				// observations from the node count as downtime.
			}
			if cmd := n.Command; cmd != nil && cmd.State == "pending" && !cmd.ExpiresAt.After(now) {
				cmd.State = "expired"
				cmd.Reason = "NO_RECEIPT"
				changed = true
				if e := c.event(n.ID, "expired", cmd.Action+" timed out", true); e != nil {
					return e
				}
			}
			if quota && n.QuotaBytes > 0 && n.State == "active" {
				t, e := fleetstats.Current(c.db, n.ID, c.now, n.ResetDay, n.Timezone)
				if e != nil {
					return e
				}
				cycle := t.Start.UTC().Format(time.RFC3339)
				if n.AlertCycle != cycle && t.RXBytes+t.TXBytes >= uint64(n.QuotaBytes) {
					n.AlertCycle = cycle
					changed = true
					if e := c.event(n.ID, "quota", "billing period RX + TX reached quota", true); e != nil {
						return e
					}
				}
			}
			if changed {
				if e := c.db.Save(n).Error; e != nil {
					return e
				}
			}
		}
		return c.advance(nodes)
	})
}
func Prune(db *gorm.DB, now time.Time) error {
	if e := db.Where("at < ?", now.Add(-24*time.Hour)).Delete(&Log{}).Error; e != nil {
		return e
	}
	if e := db.Where("at < ?", now.Add(-90*24*time.Hour)).Delete(&Event{}).Error; e != nil {
		return e
	}
	return fleetstats.Prune(db, now)
}
