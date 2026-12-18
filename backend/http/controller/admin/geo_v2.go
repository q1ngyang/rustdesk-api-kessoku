package admin

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
)

func geoResult(c *gin.Context, result any, err error) {
	var p *fleet.GeoError
	if errors.As(err, &p) {
		status := p.Status
		if status == 401 {
			status = 403
		}
		c.JSON(status, gin.H{"error": gin.H{"code": p.Code, "request_id": controlRequestID(c), "retryable": p.Retryable, "details": gin.H{"path": p.Path}}})
		return
	}
	fleetResponse(c, result, err)
}

func FleetRouting(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := controlContext(c)
	meta, ok := starrycontrol.MetadataFromContext(ctx)
	if !ok || meta.ActorUserID == 0 {
		c.Status(403)
		return
	}
	hub := fleet.Hub{DB: global.DB.WithContext(ctx)}
	id := c.Param("id")
	for _, instance := range service.RuntimeConfig(&global.Config).ServerControl.Instances {
		if instance.ID == id && instance.Enabled && instance.FleetEnabled {
			hub.CenterID = instance.ExpectedInstanceID
		}
	}
	if hub.CenterID == "" {
		controlError(c, starrycontrol.ErrInstanceNotFound)
		return
	}
	op := c.Param("op")
	var input fleet.GeoDraft
	var preview fleet.Preview
	if c.Request.Method == "POST" {
		b, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
		if e != nil {
			controlProblem(c, 413, "CONFIG_TOO_LARGE", "Request too large", false)
			return
		}
		var dst any = &input
		if op == "import" {
			rev, err := strconv.ParseUint(c.Query("revision"), 10, 64)
			if err != nil {
				controlError(c, starrycontrol.ErrRequestInvalid)
				return
			}
			input.Revision = rev
			dst = &input.Routing
		} else if op == "simulate" {
			dst = &preview
		}
		if e = fleet.DecodeGeo(b, dst); e != nil {
			geoResult(c, nil, e)
			return
		}
		if op == "draft" {
			e = hub.SaveDraft(time.Now().UTC(), meta.ActorUserID, input)
			geoResult(c, gin.H{"saved": e == nil}, e)
			return
		}
	}
	agent, e := service.AllService.StarryControlService.FleetAgent(id)
	if e != nil {
		controlError(c, e)
		return
	}
	var result any
	switch c.Request.Method + " " + op {
	case "GET capabilities":
		result, e = agent.CapabilitiesV2(ctx)
	case "GET decisions":
		limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
		if err != nil || limit < 1 || limit > 100 {
			controlError(c, starrycontrol.ErrRequestInvalid)
			return
		}
		decisionID := c.Query("decision_id")
		if decisionID != "" {
			if _, err := uuid.Parse(decisionID); err != nil || len(decisionID) != 36 {
				geoResult(c, nil, &fleet.GeoError{Status: 422, Code: "REQUEST_INVALID", Path: "/decision_id"})
				return
			}
		}
		result, e = agent.Decisions(ctx, limit, decisionID)
	case "POST simulate":
		result, e = hub.Simulate(ctx, agent, preview)
	case "POST import":
		_, e = hub.Publish(ctx, agent, meta.ActorUserID, input, false)
		result = input.Routing
	case "POST validate", "POST apply":
		result, e = hub.Publish(ctx, agent, meta.ActorUserID, input, op == "apply")
		if e == nil && op == "apply" {
			result, e = hub.View()
		}
	default:
		c.Status(404)
		return
	}
	geoResult(c, result, e)
}
