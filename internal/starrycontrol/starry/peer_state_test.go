package starry

import "testing"

func TestPeerStateReply(t *testing.T) {
	for _, tc := range []struct {
		state, transport           string
		registered, blocked, ready bool
	}{
		{"ready", "native", true, false, true}, {"ready", "websocket", true, false, true},
		{"offline", "none", true, false, false}, {"blocked", "none", true, true, false},
		{"awaiting_registration", "none", true, false, false}, {"unregistered", "none", false, false, false},
	} {
		t.Run(tc.state+"-"+tc.transport, func(t *testing.T) {
			w := peerStateReply{InstanceID: "center", Registered: &tc.registered, Blocked: &tc.blocked, Ready: &tc.ready, State: tc.state, Transport: tc.transport}
			e := &w.Enforcement
			e.Mode = "compat"
			e.Registration = "deny_when_blocked"
			e.Target = e.Registration
			e.BoundSource = e.Target
			e.VerifiedSource = "unavailable"
			e.Anonymous = "compat"
			e.Existing = "unaffected"
			if !w.valid("center") || w.valid("other") {
				t.Fatal("reply or center identity")
			}
			e.Mode = "strict"
			e.Anonymous = "deny"
			e.VerifiedSource = e.Target
			if !w.valid("center") {
				t.Fatal("strict mode")
			}
			// A missing field must never be interpreted as permission to connect.
			for _, change := range []func(*peerStateReply){
				func(v *peerStateReply) { v.Ready = nil },
				func(v *peerStateReply) { v.Registered = nil },
				func(v *peerStateReply) { v.Blocked = nil },
				func(v *peerStateReply) { v.State = "future" },
				func(v *peerStateReply) { v.Transport = "invalid" },
				func(v *peerStateReply) { v.Enforcement.Anonymous = "compat" },
				func(v *peerStateReply) { v.Enforcement.Existing = "terminated" },
				func(v *peerStateReply) { b := !*v.Ready; v.Ready = &b },
				func(v *peerStateReply) { b := !*v.Blocked; v.Blocked = &b },
				func(v *peerStateReply) { b := !*v.Registered; v.Registered = &b },
			} {
				bad := w
				change(&bad)
				if bad.valid("center") {
					t.Fatalf("invalid response accepted: %+v", bad)
				}
			}
		})
	}
}
