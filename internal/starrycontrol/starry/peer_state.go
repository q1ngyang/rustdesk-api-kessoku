package starry

import (
	"context"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol/clientgen"
)

type peerStateReply struct {
	InstanceID  string `json:"instance_id"`
	Registered  *bool  `json:"registered"`
	Blocked     *bool  `json:"blocked"`
	Ready       *bool  `json:"ready"`
	State       string `json:"state"`
	Transport   string `json:"transport"`
	Enforcement struct {
		Mode           string `json:"mode"`
		Registration   string `json:"registration"`
		Target         string `json:"target"`
		BoundSource    string `json:"bound_source"`
		VerifiedSource string `json:"verified_source"`
		Anonymous      string `json:"unidentified_source"`
		Existing       string `json:"existing_sessions"`
	} `json:"enforcement"`
}

func (w peerStateReply) valid(instance string) bool {
	if instance == "" || w.InstanceID != instance || w.Registered == nil || w.Blocked == nil || w.Ready == nil {
		return false
	}
	e := w.Enforcement
	if e.Target != "deny_when_blocked" || e.Registration != e.Target || e.BoundSource != e.Target || e.Existing != "unaffected" || (e.VerifiedSource != "unavailable" && e.VerifiedSource != e.Target) {
		return false
	}
	if !(e.Mode == "compat" && e.Anonymous == "compat" || e.Mode == "strict" && e.Anonymous == "deny") {
		return false
	}
	switch w.State {
	case "unregistered", "blocked", "offline", "awaiting_registration", "ready":
	default:
		return false
	}
	if *w.Registered != (w.State != "unregistered") || *w.Blocked != (w.State == "blocked") || *w.Ready != (w.State == "ready") {
		return false
	}
	if *w.Ready {
		return w.Transport == "websocket" || w.Transport == "native"
	}
	return w.Transport == "none"
}

func (p *Provider) PeerState(ctx context.Context, id, uuid string) (starrycontrol.PeerState, error) {
	var empty starrycontrol.PeerState
	if !validIdentifier(id, 128) || !validIdentifier(uuid, 256) {
		return empty, starrycontrol.ErrRequestInvalid
	}
	cap, err := p.ensureIdentity(ctx)
	if err != nil {
		return empty, err
	}
	if err = requireCapability(cap.Capabilities.PeerAccessState, "peer_access_state"); err != nil {
		return empty, err
	}
	if err = requireCapability(cap.Capabilities.PeerAccessScope, "peer_access_scope"); err != nil {
		return empty, err
	}
	var w peerStateReply
	input := map[string]string{"instance_id": p.instanceID, "id": id, "uuid": uuid}
	if err = p.call(ctx, clientgen.Request{Method: "POST", Path: "/control/v1/peers:state", Scope: "starry.peer.read", Body: input}, &w); err != nil {
		return empty, err
	}
	if !w.valid(p.instanceID) {
		return empty, contractResponseError()
	}
	return starrycontrol.PeerState{InstanceID: w.InstanceID, State: w.State, Transport: w.Transport, Mode: w.Enforcement.Mode}, nil
}
