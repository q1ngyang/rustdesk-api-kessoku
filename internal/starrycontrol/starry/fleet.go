package starry

import (
	"context"
	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol/clientgen"
)

func (p *Provider) SyncFleet(ctx context.Context, body fleet.Snapshot) (out fleet.Ack, err error) {
	if p.instanceID != body.CenterID {
		return out, starrycontrol.ErrRequestInvalid
	}
	ctx = starrycontrol.WithRequestMetadata(ctx, starrycontrol.RequestMetadata{Service: true, RequestID: uuid.NewString()})
	if _, err = p.ensureIdentity(ctx); err != nil {
		return
	}
	err = p.call(ctx, clientgen.Request{Method: "POST", Path: "/control/v1/fleet:sync", Scope: "starry.fleet.sync", Body: body}, &out)
	return
}
