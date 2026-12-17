package fleet

import (
	"testing"
)

func TestAutomaticRouteRespectsExistingChoices(t *testing.T) {
	h, at, offer, report, _ := setup(t)
	_, e := h.Accept(at, report)
	require(t, e)
	a := &routeAgent{agent: agent{t: t}, cap: capabilities(h.CenterID)}
	for range 2 {
		require(t, h.Sync(t.Context(), at, &a.agent))
	}
	id := offer.Node.ID
	require(t, h.DB.Model(&Node{}).Where("id = ?", id).Update("region", "jp").Error)
	a.cap.Revision = rev(t, h)
	a.cap.SyncEnabled = false
	if e = h.EnsureDefaultRoute(t.Context(), a); e == nil {
		t.Fatal("unsupported agent")
	}
	a.cap.SyncEnabled = true
	a.reject = true
	if e = h.EnsureDefaultRoute(t.Context(), a); e == nil {
		t.Fatal("unverified default")
	}
	a.reject = false
	if rev(t, h) != a.cap.Revision {
		t.Fatal("changed routing before validation")
	}
	require(t, h.EnsureDefaultRoute(t.Context(), a))
	require(t, h.Sync(t.Context(), at, a))
	if a.lastV2.Policy.Default != "auto_static" || a.lastV2.Members[0].Site.Continent != "AS" || a.lastV2.Members[0].Site.Country != "JP" {
		t.Fatal(a.lastV2)
	}
	before := rev(t, h)
	require(t, h.EnsureDefaultRoute(t.Context(), a))
	if rev(t, h) != before {
		t.Fatal("default changed twice")
	}

	if regionSite("Tokyo").Country != "" || regionSite("DE").Continent != "EU" {
		t.Fatal("invalid inference")
	}
}
func TestAutomaticRoutePreservesLegacyAndDraft(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		h, at, offer, report, _ := setup(t)
		_, e := h.Accept(at, report)
		require(t, e)
		a := &routeAgent{agent: agent{t: t}, cap: capabilities(h.CenterID)}
		for range 2 {
			require(t, h.Sync(t.Context(), at, &a.agent))
		}
		if legacy {
			require(t, h.Geo(at, 1, rev(t, h), []Rule{{Name: "keep", Strategy: "priority", Nodes: []string{offer.Node.ID}}}))
			require(t, h.Sync(t.Context(), at, &a.agent))
		} else {
			require(t, h.SaveDraft(at, 1, GeoDraft{Revision: rev(t, h), Routing: Routing{Sites: map[string]Site{}, Policy: Policy{Default: "stop", Providers: []Network{}, Rules: []DirectedRule{}, Forbid: []Forbidden{}}}}))
		}
		a.cap.Revision = rev(t, h)
		require(t, h.EnsureDefaultRoute(t.Context(), a))
		if a.reads != 0 || a.writes != 0 || a.cap.Revision != rev(t, h) {
			t.Fatal("overwrote configured policy")
		}
	}
}
