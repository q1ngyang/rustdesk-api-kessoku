package fleet

import (
	"bytes"
	"crypto/ed25519"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
	"gorm.io/gorm/clause"
)

type Receipt struct {
	ID     string   `json:"id"`
	OK     bool     `json:"ok"`
	Reason string   `json:"reason"`
	Lines  []string `json:"lines,omitempty"`
}
type Report struct {
	Operations *Operations `json:"-"`
	offer      bool
	Limits     *Limits            `json:"limits,omitempty"`
	Draining   *bool              `json:"draining,omitempty"`
	CenterID   string             `json:"center_id"`
	NodeID     string             `json:"node_id"`
	Generation uint64             `json:"generation"`
	Counter    uint64             `json:"counter"`
	Timestamp  int64              `json:"timestamp"`
	Code       string             `json:"code,omitempty"`
	PublicKey  string             `json:"public_key"`
	Version    string             `json:"version"`
	Checks     []Check            `json:"checks,omitempty"`
	Sample     *fleetstats.Sample `json:"sample,omitempty"`
	Receipt    *Receipt           `json:"receipt,omitempty"`
}
type Reply struct {
	ID           string       `json:"node_id"`
	Generation   uint64       `json:"generation"`
	Address      string       `json:"address"`
	WSSURL       string       `json:"wss_url"`
	Features     []string     `json:"features"`
	ServerKey    string       `json:"server_key"`
	State        string       `json:"state"`
	Checks       []Check      `json:"checks"`
	LeaseSeconds int          `json:"lease_seconds"`
	Command      *WireCommand `json:"command,omitempty"`
}

const Domain = "starry-fleet/v1/report\n"

func Decode(body []byte, signature string, now time.Time) (r Report, err error) {
	return DecodeReport(body, signature, now, false, false)
}

func DecodeReport(body []byte, signature string, now time.Time, v2, offered bool) (r Report, err error) {
	domain := Domain
	var target any = &r
	var extended struct {
		*Report
		Operations *Operations `json:"operations"`
	}
	if v2 {
		if !offered {
			return r, ErrInvalid
		}
		domain = DomainV2
		extended.Report = &r
		target = &extended
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil || (r.Sample != nil && r.Sample.Software != nil) || d.Decode(new(any)) != io.EOF || len(body) > 65536 || r.Timestamp < now.Unix()-90 || r.Timestamp > now.Unix()+90 || len(r.CenterID) != 36 || len(r.NodeID) != 36 || r.Counter == 0 || r.Counter > math.MaxInt64 || len(r.Checks) > 9 || !textOK(r.Version, 80) || len(r.Code) > 160 {
		return r, ErrInvalid
	}
	key, e := base64.StdEncoding.Strict().DecodeString(r.PublicKey)
	sig, se := base64.StdEncoding.Strict().DecodeString(signature)
	if e != nil || se != nil || len(key) != ed25519.PublicKeySize || base64.StdEncoding.EncodeToString(key) != r.PublicKey || !ed25519.Verify(key, append([]byte(domain), body...), sig) {
		return r, ErrDenied
	}
	if v2 {
		if !extended.Operations.valid(r) {
			return r, ErrInvalid
		}
		r.Operations = extended.Operations
	}
	r.offer = offered
	return r, nil
}

var reasonCode = regexp.MustCompile("^[A-Za-z0-9_.:-]{1,80}$")

func reason(raw string) string {
	if reasonCode.MatchString(raw) {
		return raw
	}
	return "CHECK_FAILED"
}
func review(features []string, checks []Check) ([]Check, bool) {
	ok := true
	out := make([]Check, 0, len(features))
	for _, f := range features {
		test := Check{Feature: f, Reason: "MISSING_CHECK"}
		seen := false
		for _, check := range checks {
			if check.Feature == f {
				if seen {
					test = Check{Feature: f, Reason: "DUPLICATE_CHECK"}
					break
				}
				test = check
				seen = true
				if test.OK {
					test.Reason = ""
				} else {
					test.Reason = reason(test.Reason)
				}
			}
		}
		ok = ok && test.OK
		out = append(out, test)
	}
	return out, ok
}
func (c *change) check(n *Node, checks []Check) error {
	n.Checks, n.LocalOK = review(n.Features, checks)
	n.LocalChecks = n.Checks
	if n.LocalOK {
		return nil
	}
	return c.fail(n)
}
func (c *change) fail(n *Node) error {
	n.State = "failed"
	n.Online = false
	n.Sample.Online = false
	n.CheckUntil = nil
	var msg []string
	for _, t := range n.Checks {
		if !t.OK {
			msg = append(msg, t.Feature+"="+t.Reason)
		}
	}
	return c.event(n.ID, "checks_failed", strings.Join(msg, ", "), true)
}
func (h Hub) Accept(now time.Time, r Report) (out Reply, err error) {
	if r.CenterID != h.CenterID {
		return out, ErrDenied
	}
	// Reject invalid credentials without acquiring a write lock. Repeat the
	// comparison inside the transaction to serialize revoke and concurrent use.
	valid := func(n Node) bool {
		if r.Generation != n.Generation || r.Counter <= n.Counter {
			return false
		}
		switch n.State {
		case "pending":
			return n.CodeExpiry != nil && now.Before(*n.CodeExpiry) && subtle.ConstantTimeCompare([]byte(n.CodeHash), []byte(digest(r.Code))) == 1
		case "active", "checking", "failed":
			return r.Code == "" && n.PublicKey == r.PublicKey
		}
		return false
	}
	if n, e := h.Node(r.NodeID); e != nil || !valid(n) {
		return out, ErrDenied
	}
	err = h.update(now, 0, nil, func(c *change) error {
		n, e := (Hub{c.db, c.ID}).Node(r.NodeID)
		if e != nil || !valid(n) {
			return ErrDenied
		}
		if n.State == "pending" {
			var used int64
			identity := Identity{CenterID: c.ID, Fingerprint: digest(r.PublicKey)}
			if e := c.db.Model(&Identity{}).Where(&identity).Count(&used).Error; e != nil {
				return e
			}
			if used > 0 {
				return invalid("new node key required")
			}
			if e := c.db.Create(&identity).Error; e != nil {
				return e
			}
			n.CodeHash = ""
			n.CodeExpiry = nil
			n.PublicKey = r.PublicKey
			n.State = "checking"
			deadline := c.now.Add(10 * time.Minute)
			n.CheckUntil = &deadline
			if n.Generation > 1 {
				if e := fleetstats.ResetBaseline(c.db, n.ID); e != nil {
					return e
				}
			}
			c.Revision++
			if e := c.event(n.ID, "paired", "key bound, awaiting checks", false); e != nil {
				return e
			}
		}
		n.Counter = r.Counter
		if r.Sample == nil && n.Sample.Software == nil {
			n.Version = r.Version
		}
		if n.State == "checking" && !n.LocalOK && r.Checks != nil {
			if e := c.check(&n, r.Checks); e != nil {
				return e
			}
			c.Revision++
		}
		if r.Sample != nil && n.State != "failed" {
			s := *r.Sample
			if !slices.Contains(n.Features, "system") {
				s.CPUPercent = nil
				s.MemoryPercent = nil
				s.DiskPercent = nil
			}
			if s.Online && (!textOK(s.ProcessID, 128) || s.Sequence == 0) {
				return invalid("process_id or sequence")
			}
			if !s.Online {
				s = fleetstats.Sample{}
			}
			accepted, e := fleetstats.RecordAccepted(c.db, n.ID, c.now, s)
			if e != nil {
				return invalid("sample rejected")
			}
			if accepted {
				// A late sample must not change the version of a newer worker.
				n.Version = r.Version
				if n.Online != s.Online {
					if e := c.reach(&n, s.Online); e != nil {
						return e
					}
				}
				if r.Operations != nil {
					s.Software = &r.Operations.Software
				} else if r.offer {
					s.Software = &fleetstats.Software{Backend: "negotiating"}
				}
				n.Sample = s
				n.LastSeen = &c.now
				if r.Limits != nil {
					if !r.Limits.valid() {
						return invalid("limit report")
					}
					n.Limits = *r.Limits
				}
				if r.Draining != nil && n.Draining != *r.Draining && n.MaintenanceUntil == nil {
					n.Draining = *r.Draining
					c.Revision++
				}
			}
		}
		if r.Receipt != nil {
			if e := c.receive(&n, r); e != nil {
				return e
			}
		}
		if e := c.db.Save(&n).Error; e != nil {
			return e
		}
		out = Reply{ID: n.ID, Generation: n.Generation, Address: n.Address, WSSURL: n.WSSURL, Features: n.Features, State: n.State, ServerKey: c.ServerKey, Checks: n.Checks}
		if n.State == "active" {
			if n.ready(now) && !n.Draining && c.SyncError == "" && c.LastSync != nil && now.Sub(*c.LastSync) < 60*time.Second && c.Revision == c.SyncedRevision {
				out.LeaseSeconds = 90
			}
			if cmd := n.Command; cmd != nil && cmd.State == "pending" && cmd.ExpiresAt.After(now) {
				out.Command = cmd.wire(&n, r, now)
			}
		}
		return nil
	})
	if err != nil {
		out = Reply{}
	}
	return
}
func (c *change) reach(n *Node, on bool) error {
	if n.State == "active" {
		c.Revision++
	}
	n.Online = on
	n.Sample.Online = on
	if on {
		return c.event(n.ID, "online", "relay reachable", false)
	}
	return c.event(n.ID, "offline", "relay offline", n.MaintenanceUntil == nil || !n.MaintenanceUntil.After(c.now))
}

var sensitive = regexp.MustCompile(`(?i)(password|secret|bearer|authorization|token|signature|cookie|private.key|pair.?code|sdp|candidate:|[A-Za-z0-9_+/=-]{26,})`)

func (c *change) receive(n *Node, report Report) error {
	r := *report.Receipt
	cmd := n.Command
	if cmd == nil || cmd.ID != r.ID {
		return nil // late receipt, do not discard a fresh sample
	}
	if cmd.State != "pending" {
		return nil
	}
	if !cmd.ExpiresAt.After(c.now) {
		return nil // the sweeper records the timeout
	}
	if r.OK && cmd.Process != "" {
		if why := c.receiptError(n, cmd, report); why != "" {
			r.OK = false
			r.Reason = why
		}
	}
	if !r.OK {
		cmd.State = "failed"
		cmd.Reason = reason(r.Reason)
		if cmd.Reason == "WORKER_ROLLED_BACK" && cmd.Action == "upgrade" && report.Operations != nil && n.supportsCheck() {
			d := report.Operations.Receipt
			cmd.RollbackVerified = d != nil && d.ID == cmd.ID && d.Action == cmd.Action && d.Version == cmd.Version && d.Generation == n.Generation && d.Before == cmd.Process && d.After != "" && d.After != d.Before && d.After == n.Sample.ProcessID && d.After == report.Operations.ProcessID && n.ready(c.now) && n.Draining
		}
		return c.event(n.ID, cmd.Action+"_failed", cmd.Reason, true)
	}
	switch cmd.Action {
	case "upgrade_check":
		if cmd.Single {
			if !n.Draining || n.Sample.Sessions != 0 {
				cmd.State = "failed"
				cmd.Reason = "DRAIN_REQUIRED"
				return c.event(n.ID, "upgrade_check_failed", cmd.Reason, true)
			}
			n.Command = &Command{ID: uuid.NewString(), Action: "upgrade", Version: cmd.Version, State: "pending", Process: cmd.Process, ValidUntil: cmd.ValidUntil, ExpiresAt: time.Unix(cmd.ValidUntil, 0).UTC()}
			return c.event(n.ID, "upgrade_check_confirmed", cmd.Version, false)
		}
	case "drain", "maintenance", "resume":
		n.Draining = cmd.Action != "resume"
		c.Revision++
		n.MaintenanceUntil = cmd.Until
	case "limits":
		n.Limits = cmd.Limits
	case "logs":
		if len(r.Lines) > 200 {
			return invalid("log count")
		}
		lines := []string{}
		for _, line := range r.Lines {
			if !textOK(line, 512) || sensitive.MatchString(line) {
				line = "[redacted]"
			}
			lines = append(lines, line)
		}
		for encoded, _ := json.Marshal(lines); len(encoded) > 60000; encoded, _ = json.Marshal(lines) {
			lines = lines[len(lines)/4+1:]
		}
		if e := c.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&Log{NodeID: n.ID, Lines: lines, At: c.now}).Error; e != nil {
			return e
		}
	}
	cmd.State = "succeeded"
	return c.event(n.ID, cmd.Action+"_confirmed", "node acknowledged", false)
}
