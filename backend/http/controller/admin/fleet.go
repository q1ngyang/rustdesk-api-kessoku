package admin

import (
	"errors"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
)

// FleetReport handles both negotiated routes. The signed bytes are decoded once;
// the request is never re-serialized for verification.
func FleetReport(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	now := time.Now().UTC()
	b, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 65536))
	if e != nil {
		c.Status(413)
		return
	}
	headers := c.Request.Header.Values(fleet.OpsHeader)
	offered := len(headers) == 1 && headers[0] == "1"
	r, e := fleet.DecodeReport(b, c.GetHeader("X-Starry-Signature"), now, c.FullPath() == "/api/fleet/v2/report", offered)
	if e == nil {
		for _, i := range service.RuntimeConfig(&global.Config).ServerControl.Instances {
			if i.Enabled && i.FleetEnabled && i.ExpectedInstanceID == r.CenterID {
				result, err := (fleet.Hub{DB: global.DB, CenterID: i.ExpectedInstanceID}).Accept(now, r)
				if err == nil {
					if offered {
						c.Header(fleet.OpsHeader, "1")
					}
					c.JSON(200, result)
					return
				}
				if errors.Is(err, fleet.ErrInvalid) {
					c.JSON(422, gin.H{"error": err.Error()})
					return
				}
				if !errors.Is(err, fleet.ErrDenied) {
					c.Status(503)
					return
				}
				break
			}
		}
	}
	c.JSON(403, gin.H{"error": "PAIRING_OR_SIGNATURE_REJECTED"})
}
func fleetResponse(c *gin.Context, data any, err error) {
	switch {
	case err == nil:
		successControl(c, data)
	case errors.Is(err, fleet.ErrInvalid):
		controlProblem(c, 400, "FLEET_INVALID", err.Error(), false)
	case errors.Is(err, fleet.ErrConflict):
		controlProblem(c, 409, "FLEET_CHANGED", err.Error(), true)
	case errors.Is(err, fleet.ErrMissing):
		controlProblem(c, 404, "RELAY_UNKNOWN", err.Error(), false)
	default:
		controlError(c, err)
	}
}
func Fleet(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	meta, ok := starrycontrol.MetadataFromContext(controlContext(c))
	if !ok || meta.ActorUserID == 0 {
		c.Status(403)
		return
	}
	h := fleet.Hub{DB: global.DB}
	for _, i := range service.RuntimeConfig(&global.Config).ServerControl.Instances {
		if i.ID == c.Param("id") && i.Enabled {
			if !i.FleetEnabled {
				if c.Request.Method == "GET" && c.Param("node") == "" {
					successControl(c, fleet.View{Nodes: []fleet.Node{}, Events: []fleet.Event{}})
					return
				}
				controlError(c, starrycontrol.ErrReadOnly)
				return
			}
			h.CenterID = i.ExpectedInstanceID
		}
	}
	if h.CenterID == "" {
		controlError(c, starrycontrol.ErrInstanceNotFound)
		return
	}
	now := time.Now().UTC()
	id := c.Param("node")
	if c.Request.Method == "POST" {
		var result any
		var err error
		switch {
		case id != "":
			var a fleet.Action
			if decodeControlJSON(c, &a) != nil {
				controlError(c, starrycontrol.ErrRequestInvalid)
				return
			}
			result, err = h.Action(now, meta.ActorUserID, id, a)
		case c.FullPath() == "/api/admin/server-control/v1/instances/:id/fleet/rollout":
			var a fleet.BatchRequest
			if decodeControlJSON(c, &a) != nil {
				controlError(c, starrycontrol.ErrRequestInvalid)
				return
			}
			if err = h.Batch(now, meta.ActorUserID, a); err == nil {
				result, err = h.View()
			}
		case c.FullPath() == "/api/admin/server-control/v1/instances/:id/fleet/geo":
			var a struct {
				Revision uint64       `json:"revision"`
				Geo      []fleet.Rule `json:"geo"`
			}
			if decodeControlJSON(c, &a) != nil {
				controlError(c, starrycontrol.ErrRequestInvalid)
				return
			}
			if err = h.Geo(now, meta.ActorUserID, a.Revision, a.Geo); err == nil {
				result, err = h.View()
			}
		default:
			var a struct {
				Revision uint64 `json:"revision"`
				fleet.Spec
			}
			if decodeControlJSON(c, &a) != nil {
				controlError(c, starrycontrol.ErrRequestInvalid)
				return
			}
			result, err = h.Create(now, meta.ActorUserID, a.Revision, a.Spec)
		}
		geoResult(c, result, err)
		return
	}
	if id == "" {
		v, e := h.View()
		if e == nil && c.Query("usage") == "30d" {
			e = h.LoadRecentTraffic(&v, now)
		} else if e == nil && c.Query("usage") == "1" {
			e = h.LoadUsage(&v, now)
		}
		fleetResponse(c, v, e)
		return
	}
	n, e := h.Node(id)
	if e != nil {
		fleetResponse(c, nil, e)
		return
	}
	if c.FullPath() == "/api/admin/server-control/v1/instances/:id/fleet/nodes/:node/stats" {
		span := c.DefaultQuery("span", "24h")
		if !slices.Contains([]string{"24h", "7d", "30d", "90d"}, span) {
			controlError(c, starrycontrol.ErrRequestInvalid)
			return
		}
		v, e := fleetstats.Report(h.DB, id, now, n.ResetDay, n.Timezone, span)
		fleetResponse(c, v, e)
		return
	}
	if !slices.Contains(n.Features, "logs") || n.State != "active" {
		controlError(c, starrycontrol.ErrReadOnly)
		return
	}
	log := fleet.Log{Lines: []string{}}
	e = h.DB.Limit(1).Where("node_id = ? AND at > ?", id, now.Add(-24*time.Hour)).Find(&log).Error
	fleetResponse(c, log, e)
}
