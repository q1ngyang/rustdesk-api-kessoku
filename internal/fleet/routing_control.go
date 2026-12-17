package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"time"

	"gorm.io/gorm"
)

type GeoDraft struct {
	Revision uint64 `json:"revision"`
	Routing
}
type Facts struct {
	Continent string `json:"continent,omitempty"`
	Country   string `json:"country,omitempty"`
	CityID    uint32 `json:"city_id,omitempty"`
	ASN       uint32 `json:"asn,omitempty"`
	Org       string `json:"org,omitempty"`
}
type Endpoint struct {
	IP        string `json:"ip,omitempty"`
	Facts     *Facts `json:"facts,omitempty"`
	Transport string `json:"transport"`
}
type Scenario struct {
	Controller Endpoint `json:"controller"`
	Target     Endpoint `json:"target"`
	Browser    bool     `json:"browser"`
}
type Preview struct {
	Revision uint64 `json:"revision"`
	Scenario
	Draft *Routing `json:"draft,omitempty"`
}
type SimulationV2 struct {
	CenterID                 string `json:"center_id"`
	ExpectedRevision         uint64 `json:"expected_revision"`
	ExpectedConfigGeneration uint64 `json:"expected_config_generation"`
	Scenario
	Explain bool        `json:"explain"`
	Draft   *SnapshotV2 `json:"draft,omitempty"`
}

// Only export the agreed diagnostics. Unknown upstream fields, especially
// addresses and endpoint identities, must not leak into the management UI.
type Leg struct {
	Transport string  `json:"transport"`
	RTT       *uint32 `json:"rtt_ms"`
	P95       *uint32 `json:"p95_ms"`
	Jitter    *uint32 `json:"jitter_ms"`
	Loss      *uint32 `json:"loss_bp"`
	N         int     `json:"n"`
	LastAt    *int64  `json:"last_at"`
}
type LineQuality struct {
	Source     string  `json:"source"`
	Cost       *uint64 `json:"cost_x4"`
	Confidence string  `json:"confidence"`
	Reason     string  `json:"reason"`
	Controller *Leg    `json:"controller"`
	Target     *Leg    `json:"target"`
}
type Choice struct {
	ID         string  `json:"id"`
	Generation *uint64 `json:"generation"`
	Reason     string  `json:"reason"`
	Kind       string  `json:"kind"`
}
type Candidate struct {
	ID         string       `json:"id"`
	Generation *uint64      `json:"generation"`
	Eligible   bool         `json:"eligible"`
	Rank       *int         `json:"rank"`
	Tier       *int         `json:"tier"`
	Reasons    []string     `json:"reasons"`
	Quality    *LineQuality `json:"quality"`
}
type ExplainStep struct {
	RuleID string `json:"rule_id"`
	Side   string `json:"side"`
	Field  string `json:"field"`
	Result string `json:"result"`
}
type Explanation struct {
	CenterID          string        `json:"center_id"`
	Revision          uint64        `json:"revision"`
	ConfigGeneration  uint64        `json:"config_generation"`
	GeoSnapshotID     string        `json:"geo_snapshot_id"`
	QualitySnapshotID string        `json:"quality_snapshot_id"`
	HealthSnapshotID  string        `json:"health_snapshot_id"`
	RuleID            *string       `json:"rule_id"`
	Direction         *string       `json:"direction"`
	GroupIndex        *int          `json:"group_index"`
	Trace             []ExplainStep `json:"trace"`
	Candidates        []Candidate   `json:"candidates"`
	Selection         Choice        `json:"selection"`
	Distribution      []struct {
		ID     string `json:"id"`
		Weight int    `json:"weight"`
		Total  int    `json:"total"`
	} `json:"distribution"`
	Warnings []string `json:"warnings"`
	Unknown  struct {
		Controller string `json:"controller"`
		Target     string `json:"target"`
	} `json:"unknown"`
	Transport           string  `json:"transport"`
	ControllerTransport string  `json:"controller_transport"`
	TargetTransport     string  `json:"target_transport"`
	Mode                string  `json:"mode"`
	Source              string  `json:"source"`
	DecisionID          string  `json:"decision_id,omitempty"`
	DecidedAt           int64   `json:"decided_at,omitempty"`
	PreviousSelection   *Choice `json:"previous_selection,omitempty"`
	Observation         string  `json:"observation,omitempty"`
	ObservedAt          int64   `json:"observed_at,omitempty"`
	Stage               string  `json:"stage,omitempty"`
}
type DecisionList struct {
	CenterID string        `json:"center_id"`
	Items    []Explanation `json:"items"`
}

func (s Snapshot) routed(base uint64, r Routing) SnapshotV2 {
	out := SnapshotV2{CenterID: s.CenterID, Revision: s.Revision, BaseRevision: base, SentAt: s.SentAt, LeaseSeconds: s.LeaseSeconds, Members: []MemberV2{}, Policy: r.Policy}
	for _, m := range s.Members {
		out.Members = append(out.Members, MemberV2{m, r.Sites[m.ID]})
	}
	return out
}
func (r *Routing) remove(id string) {
	if r == nil {
		return
	}
	delete(r.Sites, id)
	for _, rule := range r.Policy.Rules {
		for i, g := range rule.Groups {
			rule.Groups[i].Nodes = slices.DeleteFunc(g.Nodes, func(x string) bool { return x == id })
		}
	}
	r.Policy.Forbid = slices.DeleteFunc(r.Policy.Forbid, func(f Forbidden) bool {
		return len(f.Nodes) == 1 && f.Nodes[0] == id
	})
	for i, f := range r.Policy.Forbid {
		if f.Nodes != nil {
			r.Policy.Forbid[i].Nodes = slices.DeleteFunc(f.Nodes, func(x string) bool { return x == id })
		}
	}
}

func (h Hub) prepare(ctx context.Context, agent GeoAgent, rev uint64, r *Routing) (SimulationV2, error) {
	// The applied simulator checks both expected_revision and static
	// generation on HBBS, and the provider verifies identity via Relays.
	// Avoid another pair of reads for every side / transport comparison.
	if r == nil {
		var c Center
		if err := h.DB.First(&c, "id = ?", h.CenterID).Error; err != nil {
			return SimulationV2{}, err
		}
		if c.Routing == nil || !c.RouteConfirmed || rev != c.Revision || rev != c.SyncedRevision || c.SyncError != "" {
			return SimulationV2{}, ErrConflict
		}
		return SimulationV2{CenterID: h.CenterID, ExpectedRevision: rev, Explain: true}, nil
	}
	cap, e := agent.CapabilitiesV2(ctx)
	if e != nil {
		return SimulationV2{}, e
	}
	if cap.CenterID != h.CenterID || !slices.Contains(cap.Versions, 2) || !cap.SyncEnabled {
		return SimulationV2{}, &GeoError{409, "FLEET_V2_DISABLED", "", false}
	}
	center, s, err := h.snapshot(time.Now().UTC())
	if errors.Is(err, gorm.ErrRecordNotFound) && cap.Revision == 0 && rev == 0 {
		s = Snapshot{CenterID: h.CenterID, SentAt: time.Now().UnixMilli(), LeaseSeconds: 90, Members: []Member{}}
		err = nil
	}
	if err != nil {
		return SimulationV2{}, err
	}
	if rev != center.Revision || cap.Revision > rev || cap.Revision < center.SyncedRevision || cap.ActiveVersion == 2 && center.Routing == nil || cap.ActiveVersion != 2 && center.RouteConfirmed {
		return SimulationV2{}, ErrConflict
	}
	sim := SimulationV2{CenterID: h.CenterID, ExpectedRevision: cap.Revision, Explain: true}
	if err = r.validate(s.Members, cap); err != nil {
		return sim, err
	}
	s.Revision++
	draft := s.routed(cap.Revision, *r)
	if b, e := json.Marshal(draft); e != nil || len(b) > min(cap.Limits.BodyBytes, 1048576) {
		return sim, &GeoError{413, "CONFIG_TOO_LARGE", "/members", false}
	}
	sim.Draft = &draft
	return sim, nil
}
func (h Hub) Simulate(ctx context.Context, agent GeoAgent, q Preview) (Explanation, error) {
	for i, ep := range []Endpoint{q.Controller, q.Target} {
		side := []string{"/controller", "/target"}[i]
		if !oneOf(ep.Transport, "native", "wss") {
			return Explanation{}, policyError(side + "/transport")
		}
		if (ep.Facts != nil) == (ep.IP != "") {
			return Explanation{}, policyError(side)
		}
		if ep.IP != "" {
			if ip, e := netip.ParseAddr(ep.IP); e != nil || ip.Zone() != "" {
				return Explanation{}, policyError(side + "/ip")
			}
		}
	}
	if q.Browser && q.Controller.Transport != "wss" {
		return Explanation{}, policyError("/controller/transport")
	}
	in, err := h.prepare(ctx, agent, q.Revision, q.Draft)
	if err != nil {
		return Explanation{}, err
	}
	in.Scenario = q.Scenario
	return agent.SimulateV2(ctx, in)
}
func (h Hub) SaveDraft(now time.Time, actor uint, draft GeoDraft) error {
	if draft.Sites == nil || draft.Policy.Rules == nil || draft.Policy.Providers == nil || draft.Policy.Forbid == nil || !fallback(draft.Policy.Default) {
		return policyError("/policy")
	}
	for _, r := range draft.Policy.Rules {
		if r.Relations == nil || r.Groups == nil {
			return policyError("/policy/rules")
		}
		for _, g := range r.Groups {
			if g.Nodes == nil {
				return policyError("/policy/rules")
			}
		}
	}
	for _, p := range draft.Policy.Providers {
		if p.ASNs == nil {
			return policyError("/policy/providers")
		}
	}
	if b, e := json.Marshal(draft); e != nil || len(b) > 256000 {
		return &GeoError{413, "CONFIG_TOO_LARGE", "", false}
	}
	return h.update(now, actor, nil, func(c *change) error {
		if c.Revision != draft.Revision {
			return ErrConflict
		}
		c.Draft = &draft
		return c.event("", "route_draft", "routing draft saved", false)
	})
}
func (h Hub) Publish(ctx context.Context, agent GeoAgent, actor uint, draft GeoDraft, commit bool) (Validation, error) {
	in, err := h.prepare(ctx, agent, draft.Revision, &draft.Routing)
	if err != nil {
		return Validation{}, err
	}
	check, e := agent.ValidateV2(ctx, *in.Draft)
	if e != nil {
		return Validation{}, e
	}
	if !check.Valid || check.BaseRevision != in.ExpectedRevision || check.CenterID != h.CenterID {
		return Validation{}, ErrConflict
	}
	if !commit {
		return check, nil
	}
	// Make the desired revision durable before contacting the agent. A lost
	// acknowledgement can then be reconciled by the leased background sync.
	e = h.update(time.Now().UTC(), actor, &draft.Revision, func(c *change) error {
		if c.running() {
			return ErrConflict
		}
		c.PreviousRoute = c.Routing
		c.Routing = &draft.Routing
		c.Draft = nil
		return c.event("", "route_publish", "validated Fleet GEO v2 policy queued", false)
	})
	if e != nil {
		return Validation{}, e
	}
	return check, h.Sync(ctx, time.Now().UTC(), agent)
}
