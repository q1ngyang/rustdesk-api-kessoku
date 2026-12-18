package admin

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"io"
	"net/http"
)

func (co *Config) LinkedServices(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	state, err := service.AllService.SystemSettingService.Links()
	if err != nil {
		linkFailure(c, err)
		return
	}
	response.Success(c, state)
}
func (co *Config) ChangeServices(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var input service.LinkInput
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 48<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	actor := service.AllService.UserService.CurUser(c)
	check, err := service.AllService.SystemSettingService.ChangeLinks(controlContext(c), actor.Id, controlRequestID(c), input)
	if err != nil {
		linkFailure(c, err)
		return
	}
	response.Success(c, check)
}
func linkFailure(c *gin.Context, err error) {
	var issue *service.LinkError
	switch {
	case errors.Is(err, service.ErrPolicyConflict):
		response.Fail(c, 409, "settings_revision_conflict")
	case errors.As(err, &issue):
		c.JSON(http.StatusOK, gin.H{"code": 422, "message": issue.Code, "field": issue.Field})
	default:
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
	}
}
