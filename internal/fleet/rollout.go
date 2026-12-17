package fleet

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
)

type Rollout struct {
	EligibleSpares    []string          `json:"eligible_spares,omitempty"`
	AdmissionRevision uint64            `json:"admission_revision,omitempty"`
	Checks            map[string]string `json:"checks,omitempty"`
	PreviousVersion   string            `json:"previous_version,omitempty"`
	Restored          bool              `json:"restored,omitempty"`
	// A version may be reinstalled. A receipt and the version alone do
	// not prove the worker has been replaced.
	PreviousProcess string    `json:"previous_process,omitempty"`
	ID              string    `json:"id"`
	Nodes           []string  `json:"nodes"`
	Index           int       `json:"index"`
	State           string    `json:"state"`
	Version         string    `json:"version"`
	Phase           string    `json:"phase"`
	Reason          string    `json:"reason"`
	CommandID       string    `json:"command_id"`
	Since           time.Time `json:"since"`
}
type BatchRequest struct {
	Revision uint64   `json:"revision"`
	Version  string   `json:"version"`
	Nodes    []string `json:"nodes"`
	Cancel   bool     `json:"cancel"`
}

func (c *change) running() bool { return c.Rollout != nil && c.Rollout.State == "running" }
func (n *Node) ready(now time.Time) bool {
	return n.State == "active" && n.Online && n.LastSeen != nil && now.Sub(*n.LastSeen) < fleetstats.HeartbeatTTL
}
func (n *Node) upgradeable(now time.Time) bool {
	return (n.Sample.Software == nil || n.supportsCheck()) && n.ready(now) && !n.Draining && n.MaintenanceUntil == nil && (n.Command == nil || n.Command.State != "pending") && slices.Contains(n.Features, "upgrade") && slices.Contains(n.Features, "drain")
}
func (h Hub) Batch(now time.Time, actor uint, input BatchRequest) error {
	return h.update(now, actor, &input.Revision, func(c *change) error {
		if input.Cancel {
			if !c.running() {
				return ErrConflict
			}
			c.Rollout.State = "cancelled"
			return c.event("", "rollout_cancelled", "inspect in-flight action and drain state", false)
		}
		if c.running() || len(input.Nodes) == 0 || len(input.Nodes) > 256 || !releaseVersion.MatchString(input.Version) {
			return invalid("rollout busy, empty group or invalid version")
		}
		input.Version = strings.TrimPrefix(input.Version, "v")
		checks := make(map[string]string)
		for i, id := range input.Nodes {
			n, e := (Hub{c.db, c.ID}).Node(id)
			if e != nil {
				return e
			}
			if slices.Contains(input.Nodes[:i], id) || !n.upgradeable(now) {
				return invalid("selected relay is duplicated or not ready for upgrade")
			}
			if n.supportsCheck() {
				n.Command = c.checkUpgrade(&n, input.Version, false)
				checks[n.ID] = n.Command.ID
				if err := c.db.Save(&n).Error; err != nil {
					return err
				}
			}
		}
		c.Rollout = &Rollout{ID: uuid.NewString(), Nodes: input.Nodes, Version: input.Version, State: "running", Phase: "waiting", Since: c.now}
		if len(checks) > 0 {
			c.Rollout.Checks = checks
			c.Rollout.Phase = "preflight"
		}
		return c.event("", "rollout_started", input.Version, false)
	})
}

// One transition per tick. A receipt confirms execution, a subsequent
// observation confirms the effect. Never restart a relay with live sessions.
func (c *change) advance(nodes []Node) error {
	if !c.running() {
		return nil
	}
	job := c.Rollout
	id := job.Nodes[job.Index]
	var n *Node
	for i := range nodes {
		if nodes[i].ID == id {
			n = &nodes[i]
			break
		}
	}
	fail := func(why string) error {
		job.State = "failed"
		job.Reason = why
		c.Revision++
		return c.event(id, "rollout_failed", why, true)
	}
	if n == nil || n.State != "active" {
		return fail("MEMBER_REMOVED")
	}
	available := nodes
	if job.Phase == "waiting" && job.needsAdmission() && job.AdmissionRevision == c.Revision {
		// A heartbeat can remain healthy while HBBS refuses new traffic.
		available = make([]Node, 0, len(nodes))
		for _, candidate := range nodes {
			if slices.Contains(job.EligibleSpares, candidate.ID) {
				available = append(available, candidate)
			}
		}
	}
	spare := hasSpare(available, n, c.Geo, c.now)
	if c.Routing != nil {
		spare = c.Routing.rolloutSafe(available, n, c.now)
	}
	timeout := 10 * time.Minute
	if job.Phase == "empty" {
		timeout = 24 * time.Hour
	}
	if c.now.Sub(job.Since) > timeout {
		if job.needsAdmission() && job.AdmissionRevision != c.Revision {
			return fail("ADMISSION_UNCONFIRMED")
		}
		return fail("TIMEOUT_" + strings.ToUpper(job.Phase))
	}
	if job.Phase == "preflight" {
		// All capable members are checked before any admission change.
		// A second, short-lived check runs after this member drains.
		byID := make(map[string]*Node, len(nodes))
		for i := range nodes {
			byID[nodes[i].ID] = &nodes[i]
		}
		pending := false
		for i, member := range job.Nodes {
			want, ok := job.Checks[member]
			if !ok {
				continue
			}
			current := byID[member]
			why := ""
			switch {
			case current == nil || current.State != "active":
				why = "MEMBER_REMOVED"
			case current.Command == nil || current.Command.ID != want:
				why = "COMMAND_CHANGED"
			case current.Command.State == "pending":
				pending = true
			case current.Command.State != "succeeded":
				why = current.Command.Reason
				if why == "" {
					why = "CHECK_REQUIRED"
				}
			case !current.supportsCheck() || current.Sample.ProcessID != current.Command.Process:
				why = "CHECK_REQUIRED"
			}
			if why != "" {
				job.Index = i
				id = member
				return fail(why)
			}
		}
		if pending {
			return nil
		}
		job.Phase = "waiting"
		job.Since = c.now
		c.Revision++
		return c.event("", "rollout_checked", job.Version, false)
	}
	if job.CommandID != "" {
		if n.Command == nil || n.Command.ID != job.CommandID {
			return fail("COMMAND_CHANGED")
		}
		switch n.Command.State {
		case "pending":
			return nil
		case "succeeded":
		default:
			if job.Phase == "upgrade" && n.Command.RollbackVerified {
				// Stop the batch. Restore service only after an independent
				// fresh sample proves the rollback under the drain we set.
				job.Reason = "WORKER_ROLLED_BACK"
				job.Phase = "rollback"
				job.CommandID = ""
				job.Since = c.now
				c.Revision++
				return c.event(id, "rollout_rollback", job.PreviousVersion, true)
			}
			if n.Command.Reason != "" {
				return fail(n.Command.Reason)
			}
			return fail("COMMAND_FAILED_" + strings.ToUpper(job.Phase))
		}
	}
	if c.SyncError != "" || c.LastSync == nil || c.now.Sub(*c.LastSync) > time.Minute || c.SyncedRevision != c.Revision {
		return nil
	}
	next := func(phase string) { job.Phase = phase; job.Since = c.now; job.CommandID = ""; c.Revision++ }
	send := func(action string) error {
		previous := n.Command
		next(action)
		n.Command = &Command{ID: uuid.NewString(), Action: action, ExpiresAt: c.now.Add(5 * time.Minute), State: "pending"}
		if action == "upgrade_check" {
			n.Command = c.checkUpgrade(n, job.Version, false)
		}
		if action == "upgrade" {
			n.Command.Version = job.Version
			job.PreviousProcess = n.Sample.ProcessID
			job.PreviousVersion = n.Version
			if previous != nil && previous.Action == "upgrade_check" {
				n.Command.Process = previous.Process
				n.Command.ValidUntil = previous.ValidUntil
				n.Command.ExpiresAt = time.Unix(previous.ValidUntil, 0).UTC()
			}
		}
		job.CommandID = n.Command.ID
		if err := c.db.Save(n).Error; err != nil {
			return err
		}
		return c.event(id, "rollout_"+action, job.Version, false)
	}
	switch job.Phase {
	case "waiting":
		if !spare {
			return fail("NO_OTHER_ONLINE_RELAY")
		}
		if !n.upgradeable(c.now) || job.Checks[id] != "" && !n.supportsCheck() {
			return fail("NOT_READY")
		}
		if job.needsAdmission() && job.AdmissionRevision != c.Revision {
			return nil
		}
		job.EligibleSpares = nil
		return send("drain")
	case "drain":
		if !n.Draining {
			return fail("NOT_DRAINED")
		}
		next("empty")
	case "empty":
		if !n.Draining {
			return fail("NOT_DRAINED")
		}
		if !spare {
			return fail("NO_OTHER_ONLINE_RELAY")
		}
		if n.ready(c.now) && n.LastSeen.After(job.Since) && n.Sample.Online && n.Sample.Sessions == 0 {
			if n.supportsCheck() {
				if job.Checks == nil {
					job.Checks = make(map[string]string)
				}
				job.Checks[id] = job.ID // require v2 verification even after a v1 to v2 transition
				return send("upgrade_check")
			}
			if job.Checks[id] != "" || n.Sample.Software != nil {
				return fail("CHECK_REQUIRED")
			}
			return send("upgrade")
		}
	case "upgrade_check":
		if !spare {
			return fail("NO_OTHER_ONLINE_RELAY")
		}
		if !n.Draining || n.Sample.Sessions != 0 || !n.ready(c.now) || !n.supportsCheck() || n.Command.Process != n.Sample.ProcessID || n.Command.ValidUntil <= c.now.Unix() {
			return fail("CHECK_REQUIRED")
		}
		return send("upgrade")
	case "rollback":
		if n.ready(c.now) && n.LastSeen.After(job.Since) && n.Draining && n.Sample.Sessions == 0 && n.supportsCheck() && n.Sample.ProcessID != job.PreviousProcess && n.Version == job.PreviousVersion {
			return send("resume")
		}
	case "upgrade":
		if n.ready(c.now) && (job.Checks[id] == "" || n.supportsCheck()) && n.LastSeen.After(job.Since) && n.Sample.Online && n.Sample.ProcessID != "" && n.Sample.ProcessID != job.PreviousProcess && strings.TrimPrefix(n.Version, "v") == strings.TrimPrefix(job.Version, "v") {
			return send("resume")
		}
	case "resume":
		next("verify")
	case "verify":
		if job.needsAdmission() && job.AdmissionRevision != c.Revision {
			return nil
		}
		if job.Reason == "WORKER_ROLLED_BACK" {
			if n.ready(c.now) && n.LastSeen.After(job.Since) && !n.Draining && n.supportsCheck() && n.Sample.ProcessID != job.PreviousProcess && n.Version == job.PreviousVersion {
				job.Restored = true
				return fail(job.Reason)
			}
			return nil
		}
		if n.ready(c.now) && (job.Checks[id] == "" || n.supportsCheck()) && n.LastSeen.After(job.Since) && n.Sample.Online && n.Sample.ProcessID != "" && n.Sample.ProcessID != job.PreviousProcess && !n.Draining && strings.TrimPrefix(n.Version, "v") == strings.TrimPrefix(job.Version, "v") {
			job.PreviousProcess = ""
			if job.Index+1 == len(job.Nodes) {
				job.State = "succeeded"
				c.Revision++
				return c.event(id, "rollout_complete", job.Version, false)
			}
			job.Index++
			next("waiting")
		}
	}
	return nil
}

// Check the target's effective pools before draining it. HBBS remains the
// authority for live path quality and admission at the moment of allocation.
func hasSpare(nodes []Node, target *Node, rules []Rule, now time.Time) bool {
	spare := map[string]bool{}
	for i := range nodes {
		n := &nodes[i]
		if n.ID == target.ID || !n.ready(now) || n.Draining || n.MaintenanceUntil != nil || n.Command != nil && n.Command.State == "pending" || n.MaxSessions > 0 && n.Sample.Sessions >= n.MaxSessions || n.BandwidthMbps > 0 && n.Sample.BandwidthBPS >= uint64(n.BandwidthMbps)*1000000 {
			continue
		}
		if slices.Contains(target.Features, "wss") && !slices.Contains(n.Features, "wss") {
			continue
		}
		spare[n.ID] = true
	}
	for _, r := range rules {
		if slices.Contains(r.Nodes, target.ID) && !slices.ContainsFunc(r.Nodes, func(id string) bool { return spare[id] }) {
			return false
		}
	}
	return len(spare) > 0
}

// An upgrade must not leave a strict group with no eligible replacement.
// Automatic fallback may use another permitted node outside the group.
func (r Routing) rolloutSafe(nodes []Node, target *Node, now time.Time) bool {
	var permitted []Node
	for _, n := range nodes {
		if !r.blocked(n.ID) {
			permitted = append(permitted, n)
		}
	}
	var strict []Rule
	for _, q := range r.Policy.Rules {
		if q.OnEmpty == "auto" || q.OnEmpty == "auto_static" {
			continue
		}
		var ids []string
		for _, g := range q.Groups {
			ids = append(ids, g.Nodes...)
		}
		strict = append(strict, Rule{Nodes: ids})
	}
	return hasSpare(permitted, target, strict, now)
}
