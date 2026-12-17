package fleet

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Result struct {
	Node    Node       `json:"node"`
	Code    string     `json:"code,omitempty"`
	Expires *time.Time `json:"expires_at,omitempty"`
}
type Action struct {
	Revision uint64     `json:"revision"`
	Action   string     `json:"action"`
	Version  string     `json:"version"`
	Until    *time.Time `json:"until"`
	Limits
	Settings
}

func digest(s string) string { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
func (c *change) issue(n *Node, out *Result) error {
	var others []Node
	if err := c.db.Where("center_id = ? AND state <> ? AND id <> ?", c.ID, "deleted", n.ID).Find(&others).Error; err != nil {
		return err
	}
	if len(others) >= 256 {
		return invalid("256 node limit")
	}
	for _, o := range others {
		if o.Address == n.Address || n.WSSURL != "" && strings.EqualFold(n.WSSURL, o.WSSURL) {
			return invalid("address already registered")
		}
	}
	*n = Node{ID: n.ID, CenterID: c.ID, Generation: n.Generation + 1, State: "pending", Spec: n.Spec, Checks: []Check{}}
	out.Code = c.ID + "." + n.ID + "." + strconv.FormatUint(n.Generation, 10) + "." + rand.Text()
	n.CodeHash = digest(out.Code)
	expires := c.now.Add(15 * time.Minute)
	n.CodeExpiry = &expires
	out.Expires = &expires
	return nil
}
func (h Hub) Create(now time.Time, actor uint, rev uint64, spec Spec) (out Result, err error) {
	if err = spec.validate(); err != nil {
		return
	}
	err = h.update(now, actor, &rev, func(c *change) error {
		n := Node{ID: uuid.NewString(), Spec: spec}
		if e := c.issue(&n, &out); e != nil {
			return e
		}
		if e := c.db.Create(&n).Error; e != nil {
			return e
		}
		out.Node = n
		return c.event(n.ID, "create", "pairing code issued", false)
	})
	if err != nil {
		out = Result{}
	}
	return
}

var releaseVersion = regexp.MustCompile(`^v?[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-patch-v[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4})?$`)
var actions = map[string]string{"drain": "drain", "resume": "drain", "maintenance": "drain", "restart": "service", "stop": "service", "start": "service", "upgrade": "upgrade", "logs": "logs", "limits": "limits"}

func (l Limits) valid() bool {
	return l.MaxSessions >= 1 && l.MaxSessions <= 1000000 && l.BandwidthMbps >= 1 && l.BandwidthMbps <= 1000000 && l.SingleMbps >= 1 && l.SingleMbps <= l.BandwidthMbps
}
func (h Hub) Action(now time.Time, actor uint, id string, a Action) (out Result, err error) {
	err = h.update(now, actor, &a.Revision, func(c *change) error {
		n, e := (Hub{c.db, c.ID}).Node(id)
		if e != nil {
			return e
		}
		if n.State == "deleted" && a.Action != "repair" {
			return ErrConflict
		}
		if c.running() && slices.Contains(c.Rollout.Nodes, id) {
			if a.Action == "delete" {
				c.Rollout.State = "cancelled"
				c.Rollout.Reason = "MEMBER_REMOVED"
			} else {
				return invalid("cancel the rolling upgrade before changing this node")
			}
		}
		switch a.Action {
		case "delete", "repair":
			if a.Action == "delete" {
				n.State = "deleted"
				n.DeletedAt = &c.now
				n.CodeHash = ""
				n.PublicKey = ""
				n.CodeExpiry = nil
				n.CheckUntil = nil
				n.Command = nil
				n.Online = false
				n.LocalOK = false
				n.Sample.Online = false
				// Revocation takes precedence over incomplete routing. An empty
				// group never grants another node access to that region.
				rules := []Rule{}
				for _, r := range c.Geo {
					r.Nodes = slices.DeleteFunc(r.Nodes, func(s string) bool { return s == id })
					if len(r.Nodes) == 0 {
						if len(c.Geo) == 1 {
							continue
						}
						r.Nodes = []string{}
						if err := c.event(id, "geo_empty", "group needs a replacement relay: "+r.Name, true); err != nil {
							return err
						}
					}
					rules = append(rules, r)
				}
				c.Geo = rules
				c.Routing.remove(id)
				c.PreviousRoute.remove(id)
				if c.Draft != nil {
					c.Draft.remove(id)
				}
			} else {
				if n.State == "active" || n.State == "checking" {
					return invalid("delete active node before pairing again")
				}
				if e := c.issue(&n, &out); e != nil {
					return e
				}
			}
			if e := c.db.Delete(&Log{}, "node_id = ?", id).Error; e != nil {
				return e
			}
		case "settings":
			if e := a.Settings.valid(); e != nil {
				return e
			}
			if n.QuotaBytes != a.QuotaBytes || n.ResetDay != a.ResetDay || n.Timezone != a.Timezone {
				n.AlertCycle = ""
			}
			n.Settings = a.Settings
		default:
			feature, ok := actions[a.Action]
			if !ok || n.State != "active" || !slices.Contains(n.Features, feature) {
				return invalid("node or feature not active")
			}
			if n.Command != nil && n.Command.State == "pending" && n.Command.ExpiresAt.After(now) {
				return invalid("previous action pending")
			}
			cmd := &Command{Action: a.Action, ID: uuid.NewString(), State: "pending", ExpiresAt: c.now.Add(5 * time.Minute)}
			switch a.Action {
			case "maintenance":
				if a.Until == nil || !a.Until.After(now) || a.Until.After(now.Add(366*24*time.Hour)) {
					return invalid("invalid maintenance end")
				}
				cmd.Until = a.Until
			case "upgrade":
				if !releaseVersion.MatchString(a.Version) {
					return invalid("expected version, e.g. 1.1.16-patch-v1.4.0")
				}
				if !n.ready(now) || !n.Draining || !n.Sample.Online || n.Sample.Sessions != 0 {
					return invalid("drain first and wait for a fresh heartbeat with no sessions")
				}
				cmd.Version = strings.TrimPrefix(a.Version, "v")
				if n.Sample.Software != nil {
					if !n.supportsCheck() {
						return invalid("node does not support an approved worker upgrade")
					}
					cmd = c.checkUpgrade(&n, cmd.Version, true)
				}
			case "limits":
				if !a.Limits.valid() {
					return invalid("invalid session or Mbps limits")
				}
				cmd.Limits = a.Limits
			}
			n.Command = cmd
		}
		if e := c.db.Save(&n).Error; e != nil {
			return e
		}
		out.Node = n
		return c.event(id, a.Action, "admin request recorded", false)
	})
	if err != nil {
		out = Result{}
	}
	return
}

var iso = regexp.MustCompile("^[A-Z]{2}$")

func (h Hub) Geo(now time.Time, actor uint, rev uint64, rules []Rule) error {
	return h.update(now, actor, &rev, func(c *change) error {
		if c.Routing != nil {
			return &GeoError{409, "DOWNGRADE_BLOCKED", "/geo", false}
		}
		if rules == nil || len(rules) > 128 {
			return invalid("expected at most 128 rules")
		}
		var active []string
		if err := c.db.Model(&Node{}).Where("center_id = ? AND state = ?", c.ID, "active").Pluck("id", &active).Error; err != nil {
			return err
		}
		names := map[string]bool{}
		countries := map[string]bool{}
		for i, r := range rules {
			if !textOK(r.Name, 80) || names[r.Name] || !slices.Contains([]string{"priority", "quality", "weighted"}, r.Strategy) || len(r.Nodes) == 0 || len(r.Nodes) > 256 {
				return invalid("invalid GEO name, nodes or strategy")
			}
			names[r.Name] = true
			if (len(r.Countries) == 0) != (i == len(rules)-1) {
				return invalid("only the last rule must match all countries")
			}
			if r.Countries == nil {
				rules[i].Countries = []string{}
			}
			for _, code := range r.Countries {
				if !iso.MatchString(code) || countries[code] {
					return invalid("invalid or shadowed country")
				}
				countries[code] = true
			}
			for j, id := range r.Nodes {
				if !slices.Contains(active, id) || slices.Contains(r.Nodes[:j], id) {
					return invalid("unknown, inactive or duplicate node")
				}
			}
		}
		if encoded, _ := json.Marshal(rules); len(encoded) > 60000 {
			return invalid("GEO document exceeds 60000 bytes")
		}
		c.Geo = rules
		return c.event("", "geo", "routing updated", false)
	})
}
