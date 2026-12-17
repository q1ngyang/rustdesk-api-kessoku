package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

type routeAgent struct {
	agent
	cap                         CapabilitiesV2
	reads, writes               int
	lastV2                      SnapshotV2
	reject, throttle, wrongTime bool
}

func capabilities(id string) CapabilitiesV2 {
	c := CapabilitiesV2{CenterID: id, Versions: []int{1, 2}, ActiveVersion: 1, SyncEnabled: true}
	c.Limits.Members = 256
	c.Limits.Rules = 128
	c.Limits.PolicyBytes = 60000
	c.Limits.BodyBytes = 1048576
	return c
}
func (a *routeAgent) CapabilitiesV2(context.Context) (CapabilitiesV2, error) {
	a.reads++
	if a.throttle {
		return CapabilitiesV2{}, &GeoError{429, "REQUEST_INVALID", "", true}
	}
	return a.cap, nil
}
func (a *routeAgent) ValidateV2(_ context.Context, s SnapshotV2) (Validation, error) {
	if a.reject {
		return Validation{}, &GeoError{422, "GEO_DB_MISSING", "/policy/rules/0/controller/include/city_id", false}
	}
	return Validation{CenterID: s.CenterID, BaseRevision: s.BaseRevision, Valid: true}, nil
}
func (a *routeAgent) SyncV2(_ context.Context, s SnapshotV2) (AckV2, error) {
	a.writes++
	a.lastV2 = s
	if a.cap.Revision != s.BaseRevision {
		return AckV2{}, &GeoError{409, "REVISION_CONFLICT", "", false}
	}
	a.cap.ActiveVersion = 2
	a.cap.Revision = s.Revision
	ack := AckV2{Ack: Ack{CenterID: s.CenterID, Revision: s.Revision, Applied: true, ServerKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}, SentAt: s.SentAt, PolicyVersion: 2}
	if a.wrongTime {
		ack.SentAt--
	}
	return ack, nil
}
func (a *routeAgent) SimulateV2(_ context.Context, s SimulationV2) (Explanation, error) {
	return Explanation{CenterID: s.CenterID, Revision: s.ExpectedRevision}, nil
}
func (a *routeAgent) Decisions(context.Context, int, string) (DecisionList, error) {
	return DecisionList{}, nil
}

func TestV2DraftLeaseAndRevocation(t *testing.T) {
	h, at, o, r, _ := setup(t)
	_, e := h.Accept(at, r)
	require(t, e)
	a := &routeAgent{agent: agent{t: t}, cap: capabilities(h.CenterID)}
	for range 2 {
		require(t, h.Sync(t.Context(), at, &a.agent))
	}
	a.cap.Revision = rev(t, h)
	id := o.Node.ID
	d := GeoDraft{Revision: a.cap.Revision, Routing: Routing{Sites: map[string]Site{id: {Country: "JP"}}, Policy: Policy{
		Providers: []Network{}, Forbid: []Forbidden{}, Default: "auto", Rules: []DirectedRule{{ID: "one", Name: "local", Direction: "forward", Relations: []string{"same_city"}, Groups: []NodeGroup{{Strategy: "priority", Nodes: []string{id}}}, OnEmpty: "stop"}},
	}}}
	require(t, h.SaveDraft(at, 1, d))
	if rev(t, h) != d.Revision {
		t.Fatal("draft modified live revision")
	}
	a.reject = true
	_, e = h.Publish(t.Context(), a, 1, d, true)
	var p *GeoError
	if !errors.As(e, &p) || p.Code != "GEO_DB_MISSING" || a.writes != 0 {
		t.Fatal(e)
	}
	a.reject = false
	_, e = h.Publish(t.Context(), a, 1, d, false)
	require(t, e)
	if a.writes != 0 {
		t.Fatal("validate had side effects")
	}
	_, e = h.Publish(t.Context(), a, 1, d, true)
	require(t, e)
	v, e := h.View()
	require(t, e)
	if v.Routing == nil || v.Draft != nil || !v.RouteConfirmed || v.SyncedRevision != d.Revision+1 || a.lastV2.Members[0].Site.Country != "JP" {
		t.Fatal("bad state", v.SyncError)
	}
	_, e = h.Publish(t.Context(), a, 1, d, true)
	if !errors.Is(e, ErrConflict) {
		t.Fatal("stale revision accepted")
	}
	if h.Geo(at, 1, v.Revision, []Rule{}) == nil {
		t.Fatal("v1 downgrade")
	}
	a.throttle = true
	before := a.reads
	preview := Preview{Revision: v.Revision, Scenario: Scenario{Controller: Endpoint{Transport: "native", Facts: &Facts{}}, Target: Endpoint{Transport: "wss", IP: "198.51.100.10"}}}
	explained, err := h.Simulate(t.Context(), a, preview)
	require(t, err)
	if explained.Revision != v.Revision || a.reads != before {
		t.Fatal("applied preview re-read discovery or used a stale revision")
	}
	preview.Revision--
	if _, err := h.Simulate(t.Context(), a, preview); !errors.Is(err, ErrConflict) {
		t.Fatal("stale preview")
	}
	preview.Browser = true
	if _, err := h.Simulate(t.Context(), a, preview); !errors.As(err, &p) || p.Path != "/controller/transport" {
		t.Fatal("wrong WebClient role")
	}
	t1 := time.Now().Add(time.Second)
	require(t, h.Sync(t.Context(), t1, a))
	if a.reads != before || a.writes != 2 {
		t.Fatal("steady sync used read quota")
	}
	a.wrongTime = true
	require(t, h.Sync(t.Context(), t1.Add(time.Second), a))
	v, e = h.View()
	require(t, e)
	if v.SyncError != "FLEET_ACK_INVALID" || !v.LastSync.Equal(t1) {
		t.Fatal("accepted corrupted ack", v.SyncError)
	}
	a.throttle = false
	a.wrongTime = false
	_, e = h.Action(t1, 1, id, Action{Action: "delete", Revision: v.Revision})
	require(t, e)
	require(t, h.Sync(t.Context(), t1.Add(2*time.Second), a))
	if len(a.lastV2.Members) != 0 || len(a.lastV2.Policy.Rules[0].Groups[0].Nodes) != 0 {
		t.Fatal("revocation left references")
	}
	v, e = h.View()
	require(t, e)
	if len(v.Routing.Sites) != 0 || v.SyncError != "" {
		t.Fatal("stale routing state")
	}
}
func TestV2LostReceipt(t *testing.T) {
	h, at, _, _, _ := setup(t)
	a := &routeAgent{agent: agent{t: t}, cap: capabilities(h.CenterID), wrongTime: true}
	a.cap.Revision = rev(t, h)
	r := GeoDraft{Revision: a.cap.Revision, Routing: Routing{Sites: map[string]Site{}, Policy: Policy{Providers: []Network{}, Forbid: []Forbidden{}, Rules: []DirectedRule{}, Default: "auto"}}}
	_, err := h.Publish(t.Context(), a, 1, r, true)
	require(t, err)
	v, err := h.View()
	require(t, err)
	if v.RouteConfirmed || v.SyncError != "FLEET_ACK_INVALID" || v.Routing == nil || a.cap.Revision != v.Revision {
		t.Fatalf("bad receipt marked complete %v", v.SyncError)
	}
	a.wrongTime = false
	require(t, h.Sync(t.Context(), at.Add(time.Minute), a))
	v, err = h.View()
	require(t, err)
	if !v.RouteConfirmed || v.SyncedRevision != v.Revision || v.Revision != r.Revision+1 || v.SyncError != "" || a.lastV2.BaseRevision != v.Revision {
		t.Fatal("same revision did not recover")
	}
}

func TestGeoStrictInput(t *testing.T) {
	good := `{"revision":1,"sites":{},"policy":{"default":"auto","forbid":[],"rules":[],"providers":[]}}`
	require(t, DecodeGeo([]byte(good), new(GeoDraft)))
	for _, bad := range []string{
		strings.Replace(good, "1", "1.5", 1), strings.Replace(good, "sites", "Sites", 1),
		strings.Replace(good, `"rules":[]`, `"rules":null`, 1),
		strings.Replace(good, `"rules":[]`, `"rules":[],"rules":[]`, 1),
		strings.Replace(good, `"sites":{}`, `"sites":{"x":{"city_id":0}}`, 1),
		strings.Replace(good, `"revision":1,`, "", 1), good + good,
	} {
		if DecodeGeo([]byte(bad), new(GeoDraft)) == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestGeoSharedVectors(t *testing.T) {
	var v struct {
		Sync    SnapshotV2
		Library map[string]DirectedRule `json:"rule_library"`
		Cases   []struct {
			ID     string
			Rules  []string
			Forbid []Forbidden
			Expect struct {
				Winner *string
				Rule   *string
			}
		}
		Aliases map[string]string
	}
	raw, e := os.ReadFile("../../docs/releases/v3.1.0/fleet-geo-v2.vectors.json")
	require(t, e)
	require(t, json.Unmarshal(raw, &v))
	if len(v.Cases) != 52 {
		t.Fatal("unexpected case count")
	}
	for _, item := range v.Cases {
		t.Run(item.ID, func(t *testing.T) {
			r := Routing{Sites: map[string]Site{}, Policy: v.Sync.Policy}
			s := Snapshot{CenterID: v.Sync.CenterID}
			for _, m := range v.Sync.Members {
				r.Sites[m.ID] = m.Site
				s.Members = append(s.Members, m.Member)
			}
			if item.Forbid != nil {
				r.Policy.Forbid = item.Forbid
			}
			for _, name := range item.Rules {
				r.Policy.Rules = append(r.Policy.Rules, v.Library[name])
			}
			wire, e := json.Marshal(GeoDraft{Revision: 1, Routing: r})
			require(t, e)
			var decoded GeoDraft
			require(t, DecodeGeo(wire, &decoded))
			require(t, decoded.validate(s.Members, capabilities(s.CenterID)))
			rebuilt := s.routed(1, decoded.Routing)
			if len(rebuilt.Members) != len(v.Sync.Members) || len(rebuilt.Policy.Rules) != len(item.Rules) {
				t.Fatal("lossy routing document")
			}
			if x := item.Expect.Winner; x != nil && *x != "static" && (v.Aliases[*x] == "" || decoded.blocked(v.Aliases[*x])) {
				t.Fatal("expected node excluded")
			}
		})
	}
}
