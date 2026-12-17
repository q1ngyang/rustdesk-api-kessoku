package fleet

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
)

const OpsHeader = "X-Starry-Fleet-Ops"
const DomainV2 = "starry-fleet/v2/report\n"

type Operations struct {
	fleetstats.Software
	Receipt *OperationReceipt `json:"receipt,omitempty"`
}
type OperationReceipt struct {
	ID         string `json:"id"`
	Generation uint64 `json:"generation"`
	Action     string `json:"action"`
	Version    string `json:"version"`
	Before     string `json:"before_process_id"`
	After      string `json:"after_process_id,omitempty"`
	ValidUntil int64  `json:"valid_until,omitempty"`
}

var imageDigest = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

func (o *Operations) valid(r Report) bool {
	if o == nil || r.Sample == nil || r.Code != "" || !releaseVersion.MatchString(o.SupervisorVersion) || !reasonCode.MatchString(o.Recovery) {
		return false
	}
	if o.Backend != "none" && o.Backend != "external_image" && o.Backend != "approved_worker" {
		return false
	}
	if o.Selected != "installed" && !releaseVersion.MatchString(o.Selected) || o.ImageDigest != "" && !imageDigest.MatchString(o.ImageDigest) {
		return false
	}
	if r.Sample.Online {
		if !releaseVersion.MatchString(o.WorkerVersion) || o.WorkerVersion != r.Version || o.ProcessID != r.Sample.ProcessID || !textOK(o.ProcessID, 128) {
			return false
		}
	} else if o.WorkerVersion != "" || o.ProcessID != "" {
		return false
	}
	if d := o.Receipt; d != nil {
		if r.Receipt == nil || d.ID != r.Receipt.ID || d.Generation != r.Generation || d.Action != "upgrade" && d.Action != "upgrade_check" || !textOK(d.Before, 128) || len(d.After) > 128 || len(d.Version) > 80 {
			return false
		}
	}
	return true
}

// WireCommand deliberately excludes orchestration metadata. In particular,
// upgrade_check must not inherit the three zero limits of a v1 command.
type WireCommand struct {
	ID        string     `json:"id"`
	Action    string     `json:"action"`
	State     string     `json:"state"`
	Version   string     `json:"version,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
	Until     *time.Time `json:"until,omitempty"`
	*Limits
}

func (cmd *Command) wire(n *Node, r Report, now time.Time) *WireCommand {
	w := &WireCommand{ID: cmd.ID, Action: cmd.Action, State: cmd.State, Version: cmd.Version, ExpiresAt: cmd.ExpiresAt, Until: cmd.Until}
	if cmd.Action != "upgrade_check" && cmd.Action != "upgrade" {
		w.Limits = &cmd.Limits
		return w
	}
	if r.offer && r.Operations == nil {
		return nil
	}
	if cmd.Process != "" {
		if r.Operations == nil || !n.supportsCheck() || !n.ready(now) || n.Sample.ProcessID != cmd.Process {
			return nil
		}
		if cmd.Action == "upgrade" && (!n.Draining || n.Sample.Sessions != 0 || cmd.ValidUntil <= now.Unix()) {
			return nil
		}
	} else if r.Operations != nil {
		return nil
	}
	return w
}

func (n *Node) supportsCheck() bool {
	return n.Sample.Software != nil && n.Sample.Software.Backend == "approved_worker" &&
		slices.Contains(n.Features, "upgrade") && slices.Contains(n.Features, "drain") && n.Sample.Online && n.Sample.ProcessID != ""
}

func (c *change) checkUpgrade(n *Node, version string, single bool) *Command {
	return &Command{ID: uuid.NewString(), Action: "upgrade_check", State: "pending", Version: version,
		Process: n.Sample.ProcessID, Single: single, ExpiresAt: c.now.Add(5 * time.Minute)}
}

func (c *change) receiptError(n *Node, cmd *Command, r Report) string {
	o := r.Operations
	if o == nil || o.Receipt == nil || !n.supportsCheck() {
		return "CHECK_REQUIRED"
	}
	d := o.Receipt
	if d.ID != cmd.ID || d.Generation != n.Generation || d.Action != cmd.Action || d.Version != cmd.Version || d.Before != cmd.Process || d.After != n.Sample.ProcessID || d.After != o.ProcessID || !n.ready(c.now) {
		return "RECEIPT_MISMATCH"
	}
	if cmd.Action == "upgrade_check" {
		if d.After != d.Before || d.ValidUntil <= c.now.Unix() || d.ValidUntil > r.Timestamp+60 {
			return "CHECK_REQUIRED"
		}
		cmd.ValidUntil = min(d.ValidUntil, c.now.Unix()+60)
	} else if d.After == d.Before || strings.TrimPrefix(n.Version, "v") != cmd.Version || !n.Draining {
		return "WORKER_MISMATCH"
	}
	return ""
}
