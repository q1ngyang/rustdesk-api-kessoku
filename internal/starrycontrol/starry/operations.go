package starry

import (
	"context"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol/clientgen"
)

var _ fleet.InventoryReader = (*Provider)(nil)

func (p *Provider) OperationsInventory(ctx context.Context, center string, revision uint64) (v fleet.OperationsInventory, err error) {
	if p.instanceID != center {
		return v, starrycontrol.ErrRequestInvalid
	}
	var cap struct {
		CenterID  string `json:"center_id"`
		Revision  uint64 `json:"revision"`
		Inventory int    `json:"relay_inventory"`
	}
	if err = p.geoCall(ctx, clientgen.Request{Method: "GET", Path: "/control/v2/fleet/operations/capabilities", Scope: "starry.control.read"}, &cap); err != nil {
		return
	}
	if cap.Inventory != 1 || cap.CenterID != center || cap.Revision != revision {
		return v, starrycontrol.ErrUnavailable
	}
	err = p.geoCall(ctx, clientgen.Request{Method: "GET", Path: "/control/v2/fleet/relays", Scope: "starry.relay.read"}, &v)
	if err == nil && (v.CenterID != center || v.Revision != revision) {
		return fleet.OperationsInventory{}, starrycontrol.ErrUnavailable
	}
	return
}
