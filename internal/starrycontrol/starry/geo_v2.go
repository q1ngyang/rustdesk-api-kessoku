package starry

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol/clientgen"
)

var _ fleet.GeoAgent = (*Provider)(nil)
var geoPointer = regexp.MustCompile("^(/[A-Za-z0-9_~-]+){0,16}$")

func (p *Provider) geoCall(ctx context.Context, req clientgen.Request, out any) error {
	id := uuid.NewString()
	ctx = starrycontrol.WithRequestMetadata(ctx, starrycontrol.RequestMetadata{Service: true, RequestID: id})
	// Discovery or inventory (including the v1 handshake) precedes
	// every validation and simulation. V2 POSTs independently bind center_id at
	// both the Agent and HBBS. A lease renewal must survive read throttling.
	if req.Method == "GET" {
		if _, err := p.ensureIdentity(ctx); err != nil {
			return err
		}
	}
	req.RequestID = id
	_, problem := p.client.Do(ctx, req, out)
	if problem == nil {
		return nil
	}
	var remote *clientgen.HTTPError
	if !errors.As(problem, &remote) {
		return starrycontrol.ErrUnavailable
	}
	detail := remote.Problem
	e := &fleet.GeoError{Status: detail.Status, Code: detail.Code, Retryable: detail.Retryable}
	var fields []struct {
		Path string `json:"path"`
	}
	if json.Unmarshal(detail.Errors, &fields) == nil && len(fields) > 0 && len(fields[0].Path) < 256 && geoPointer.MatchString(fields[0].Path) {
		e.Path = fields[0].Path
	}
	return e
}
func (p *Provider) CapabilitiesV2(ctx context.Context) (v fleet.CapabilitiesV2, err error) {
	err = p.geoCall(ctx, clientgen.Request{Method: "GET", Path: "/control/v2/fleet/capabilities", Scope: "starry.control.read"}, &v)
	if err == nil && (p.instanceID != v.CenterID || !slices.Contains(v.Versions, 2) || (v.ActiveVersion != 1 && v.ActiveVersion != 2) || v.Limits.PolicyBytes <= 0 || v.Limits.BodyBytes <= 0 || v.Limits.Members <= 0 || v.Limits.Rules <= 0 || v.GeoSnapshotID == "" || len(v.Databases) == 0 || len(v.Transports) == 0) {
		err = starrycontrol.ErrUnavailable
	}
	return
}
func (p *Provider) ValidateV2(ctx context.Context, body fleet.SnapshotV2) (v fleet.Validation, err error) {
	if p.instanceID != body.CenterID {
		return v, starrycontrol.ErrRequestInvalid
	}
	err = p.geoCall(ctx, clientgen.Request{Method: "POST", Path: "/control/v2/fleet:validate", Scope: "starry.fleet.sync", Body: body}, &v)
	return
}
func (p *Provider) SyncV2(ctx context.Context, body fleet.SnapshotV2) (v fleet.AckV2, err error) {
	if p.instanceID != body.CenterID {
		return v, starrycontrol.ErrRequestInvalid
	}
	err = p.geoCall(ctx, clientgen.Request{Method: "POST", Path: "/control/v2/fleet:sync", Scope: "starry.fleet.sync", Body: body}, &v)
	return
}
func (p *Provider) SimulateV2(ctx context.Context, body fleet.SimulationV2) (v fleet.Explanation, err error) {
	if p.instanceID != body.CenterID {
		return v, starrycontrol.ErrRequestInvalid
	}
	inventory, e := p.Relays(ctx)
	if e != nil {
		return v, e
	}
	body.ExpectedConfigGeneration = inventory.ConfigGeneration
	err = p.geoCall(ctx, clientgen.Request{Method: "POST", Path: "/control/v2/allocations:simulate", Scope: "starry.relay.simulate", Body: body}, &v)
	if err != nil {
		return
	}
	expected, mode := body.ExpectedRevision, "applied"
	if body.Draft != nil {
		expected, mode = body.Draft.Revision, "draft"
	}
	if v.CenterID != p.instanceID || v.ConfigGeneration != inventory.ConfigGeneration ||
		v.Revision != expected || v.Mode != mode || v.Candidates == nil || v.GeoSnapshotID == "" || v.HealthSnapshotID == "" ||
		v.ControllerTransport != body.Controller.Transport || v.TargetTransport != body.Target.Transport ||
		!slices.Contains([]string{"none", "static", "managed"}, v.Selection.Kind) {
		err = starrycontrol.ErrUnavailable
	}
	return
}
func (p *Provider) Decisions(ctx context.Context, limit int, id string) (v fleet.DecisionList, err error) {
	err = p.geoCall(ctx, clientgen.Request{Method: "GET", Path: "/control/v2/fleet/decisions", Scope: "starry.relay.read", Limit: limit, DecisionID: id}, &v)
	if err != nil {
		return
	}
	if v.CenterID != p.instanceID || v.Items == nil || len(v.Items) > limit {
		return v, starrycontrol.ErrUnavailable
	}
	for _, item := range v.Items {
		if item.CenterID != p.instanceID || item.DecisionID == "" || id != "" && id != item.DecisionID {
			return fleet.DecisionList{}, starrycontrol.ErrUnavailable
		}
	}
	return
}
