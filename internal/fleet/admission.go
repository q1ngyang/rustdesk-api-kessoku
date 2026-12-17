package fleet

import (
	"context"
	"slices"
	"strings"
	"time"
)

// OperationsInventory is a read-only observation by the centre. A node's
// signed "resume" receipt alone does not imply the centre can route to it.
type OperationsInventory struct {
	CenterID string            `json:"center_id"`
	Revision uint64            `json:"revision"`
	Relays   []OperationsRelay `json:"relays"`
}
type OperationsRelay struct {
	Address    string    `json:"id"`
	Source     string    `json:"source"`
	Node       string    `json:"node_id"`
	Generation uint64    `json:"generation"`
	Observed   time.Time `json:"observed_at"`
	Eligible   []string  `json:"eligible_for"`
	Admission  *bool     `json:"admission_open"`
}
type InventoryReader interface {
	OperationsInventory(context.Context, string, uint64) (OperationsInventory, error)
}

func (v OperationsInventory) ready(s Snapshot, id string, since, now time.Time) bool {
	if v.CenterID != s.CenterID || v.Revision != s.Revision {
		return false
	}
	for _, m := range s.Members {
		if id != m.ID || !m.Available || m.Checking {
			continue
		}
		found := false
		for _, r := range v.Relays {
			if r.Node != id && !strings.EqualFold(r.Address, m.Address) {
				continue
			}
			if found || r.Source != "fleet" || r.Node != id || r.Generation != m.Generation || !strings.EqualFold(r.Address, m.Address) ||
				r.Admission == nil || !*r.Admission || !r.Observed.After(since) || r.Observed.After(now.Add(5*time.Second)) ||
				now.Sub(r.Observed) > 45*time.Second || !slices.Contains(r.Eligible, "native") || (m.WSSURL != "" && !slices.Contains(r.Eligible, "wss")) {
				return false
			}
			found = true
		}
		return found
	}
	return false
}

func (j *Rollout) needsAdmission() bool {
	return j != nil && j.State == "running" && (j.Phase == "verify" || j.Phase == "waiting") && j.Index >= 0 && j.Index < len(j.Nodes) && j.Checks[j.Nodes[j.Index]] != ""
}

// Read before renewing the snapshot so an in-flight replacement cannot be
// mistaken for a probe of that revision. A failed read never stops renewal.
func confirmAdmission(ctx context.Context, agent Syncer, center Center, s Snapshot, at time.Time) (bool, []string) {
	job := center.Rollout
	if !job.needsAdmission() || center.SyncedRevision != s.Revision {
		return false, nil
	}
	reader, ok := agent.(InventoryReader)
	if !ok {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, err := reader.OperationsInventory(ctx, s.CenterID, s.Revision)
	if err != nil || v.CenterID != s.CenterID || v.Revision != s.Revision {
		return false, nil
	}
	id := job.Nodes[job.Index]
	if job.Phase == "verify" {
		return v.ready(s, id, job.Since, at), nil
	}
	var spares []string
	for _, m := range s.Members {
		if m.ID != id && v.ready(s, m.ID, time.Time{}, at) {
			spares = append(spares, m.ID)
		}
	}
	return true, spares
}
