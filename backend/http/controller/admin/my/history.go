package my

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
)

func (ct *Peer) History(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	var q service.HistoryQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	ctx := c.Request.Context()
	page, err := service.PersonalHistory(ctx, u.Id, q)
	if errors.Is(err, service.ErrHistoryRange) {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	recent, err := service.RecentDevices(ctx, u.Id)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	response.Success(c, gin.H{"list": page.List, "total": page.Total, "recent": recent, "sync": service.RecentSync(ctx, u.Id)})
}

func (ct *Peer) RecentSync(c *gin.Context) {
	var in struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Enabled == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	u := service.AllService.UserService.CurUser(c)
	if err := service.SetRecentSync(c.Request.Context(), u.Id, *in.Enabled); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	response.Success(c, gin.H{"sync": *in.Enabled})
}
