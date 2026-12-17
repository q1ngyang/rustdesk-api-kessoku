package clientgen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestFleetV2PathsAndDecisionQuery(t *testing.T) {
	const prefix = "/control/v2/"
	want := map[string]string{
		"GET fleet/capabilities":    "starry.control.read",
		"GET fleet/decisions":       "starry.relay.read",
		"POST fleet:validate":       "starry.fleet.sync",
		"POST fleet:sync":           "starry.fleet.sync",
		"POST allocations:simulate": "starry.relay.simulate",
	}
	for spec, scope := range want {
		method, path, _ := strings.Cut(spec, " ")
		policy, ok := controlRequestPolicy(method, prefix+path)
		if !ok || policy.scope != scope || policy.bodyRequired != (method == "POST") || policy.ifMatchRequired || policy.idempotencyRequired {
			t.Errorf("invalid v2 contract %s", spec)
		}
	}
	id := uuid.NewString()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != prefix+"fleet/decisions" || r.Method != "GET" || r.URL.Query().Get("decision_id") != id || r.URL.Query().Get("limit") != "20" || len(r.URL.Query()) != 2 {
			t.Error("decision query did not round-trip")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"items":[]}`))
	}))
	defer server.Close()
	grants := 0
	c, err := New(server.URL, server.Client(), func(_ context.Context, scope string) (string, error) {
		if scope != "starry.relay.read" {
			t.Error(scope)
		}
		grants++
		return "test", nil
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	valid := Request{Method: "GET", Path: prefix + "fleet/decisions", Scope: "starry.relay.read", RequestID: uuid.NewString(), DecisionID: id, Limit: 20}
	for _, modify := range []func(*Request){
		func(q *Request) { q.Limit = 101 }, func(q *Request) { q.Limit = 0 },
		func(q *Request) { q.DecisionID = "invalid" },
		func(q *Request) { q.Scope = "starry.control.read" },
		func(q *Request) { q.Path = prefix + "fleet/capabilities"; q.Scope = "starry.control.read" },
	} {
		q := valid
		modify(&q)
		if _, err = c.Do(t.Context(), q, nil); err == nil || grants != 0 {
			t.Fatal("accepted malformed decision lookup")
		}
	}
	var out map[string]any
	if _, err = c.Do(t.Context(), valid, &out); err != nil || grants != 1 || out["items"] == nil {
		t.Fatal(err)
	}
}
