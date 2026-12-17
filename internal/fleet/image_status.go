package fleet

import (
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
)

// ImageStatus is the minimum local read model needed by the optional
// deployment-side image updater. It grants no lease or Docker access.
type ImageStatus struct {
	Node       string `json:"node"`
	Identity   string `json:"identity"`
	Generation uint64 `json:"generation"`
	Sequence   uint64 `json:"sequence"`
	Process    string `json:"process"`
	Version    string `json:"version"`
	Seen       int64  `json:"seen_ms"`
	Sessions   int    `json:"sessions"`
	Drained    bool   `json:"drained"`
	Current    bool   `json:"current"`
	Spare      bool   `json:"spare"`
}

func ReadImageStatus(db *gorm.DB, id string, now time.Time) (out ImageStatus, err error) {
	err = db.Transaction(func(tx *gorm.DB) error {
		var n Node
		if err := tx.Where("id = ?", id).Take(&n).Error; err != nil {
			return err
		}
		if n.State != "active" || n.PublicKey == "" || !slices.Contains(n.Features, "drain") || slices.Contains(n.Features, "upgrade") {
			return errors.New("expected an active relay with external image updates and drain capability")
		}
		var c Center
		if err := tx.Where("id = ?", n.CenterID).Take(&c).Error; err != nil {
			return err
		}
		out = ImageStatus{Node: n.ID, Identity: digest(n.PublicKey), Generation: n.Generation, Version: n.Version, Sequence: n.Sample.Sequence, Process: digest(n.Sample.ProcessID), Sessions: n.Sample.Sessions}
		if n.LastSeen != nil {
			out.Seen = n.LastSeen.UnixMilli()
		}
		out.Drained = n.Draining && n.MaintenanceUntil == nil && n.Sample.Sessions == 0
		out.Current = n.ready(now) && !n.LastSeen.After(now) && n.Sample.Online && n.Sample.Software != nil && n.Sample.Software.Backend == "external_image" &&
			(n.Command == nil || n.Command.State != "pending") && (c.Rollout == nil || c.Rollout.State != "running") &&
			c.SyncError == "" && c.LastSync != nil && !c.LastSync.After(now) && now.Sub(*c.LastSync) < time.Minute && c.SyncedRevision == c.Revision
		if !out.Current {
			return nil
		}
		var all []Node
		if err := tx.Where("center_id = ? AND state = ?", c.ID, "active").Find(&all).Error; err != nil {
			return err
		}
		out.Spare = hasSpare(all, &n, c.Geo, now)
		if c.Routing != nil {
			out.Spare = c.RouteConfirmed && c.Routing.rolloutSafe(all, &n, now)
		}
		return nil
	})
	return
}
