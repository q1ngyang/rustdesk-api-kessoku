package fleet

import (
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestV2SharedDatabaseIsolatesDraftsAndMembers(t *testing.T) {
	one, at, n, report, _ := setup(t)
	_, e := one.Accept(at, report)
	require(t, e)
	a := agent{t: t}
	for range 2 {
		require(t, one.Sync(t.Context(), at, &a))
	}
	two := Hub{DB: one.DB, CenterID: uuid.NewString()}
	policy := Routing{Sites: map[string]Site{n.Node.ID: {Country: "JP"}}, Policy: Policy{Providers: []Network{}, Rules: []DirectedRule{}, Forbid: []Forbidden{}, Default: "auto"}}
	d := GeoDraft{Revision: rev(t, one), Routing: policy}
	require(t, one.SaveDraft(at, 7, d))
	if second, err := two.View(); err != nil || second.Draft != nil || len(second.Nodes) != 0 || len(second.Events) != 0 {
		t.Fatal("leaked inventory, draft or audit entry")
	}
	remote := &routeAgent{agent: a, cap: capabilities(two.CenterID)}
	for _, hub := range []Hub{one, two} {
		d.Revision = rev(t, hub)
		_, err := hub.Publish(t.Context(), remote, 7, d, true)
		var g *GeoError
		if !errors.As(err, &g) || remote.writes != 0 {
			t.Fatal(err)
		}
		if hub.CenterID == two.CenterID && g.Code != "NODE_REFERENCE_INVALID" {
			t.Fatal("unexpected reference validation", err)
		}
	}
	d.Sites = map[string]Site{}
	d.Revision = 0
	_, err := two.Publish(t.Context(), remote, 7, d, true)
	require(t, err)
	second, err := two.View()
	require(t, err)
	first, err := one.View()
	require(t, err)
	if !second.RouteConfirmed || second.Revision != 1 || first.Routing != nil || first.Draft == nil || first.Draft.Sites[n.Node.ID].Country != "JP" {
		t.Fatal("cross-centre write")
	}
}
