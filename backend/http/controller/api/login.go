package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/request/api"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response"
	apiResp "github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response/api"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/utils"
)

type Login struct {
}

// Login 登录
// @Tags 登录
// @Summary 登录
// @Description 登录
// @Accept  json
// @Produce  json
// @Param body body api.LoginForm true "登录表单"
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /login [post]
func (l *Login) Login(c *gin.Context) {
	if !service.CurrentPolicy(&global.Config).Password {
		response.Error(c, response.TranslateMsg(c, "PwdLoginDisabled"))
		return
	}

	// 检查登录限制
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, needCaptcha := loginLimiter.CheckSecurityStatus(clientIp)
	if banned || needCaptcha {
		response.Error(c, response.TranslateMsg(c, "LoginBanned"))
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	f := &api.LoginForm{}
	err := c.ShouldBindJSON(f)
	//fmt.Println(f)
	if err != nil {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	f.Id = utils.NormalizeRustDeskID(f.Id)

	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, errList[0])
		return
	}

	binding := service.TwoFactorChallengeBinding{Client: f.DeviceInfo.Type, DeviceID: f.Id, UUID: f.Uuid, Platform: f.DeviceInfo.Os}
	secondFactor := f.Type == "email_code" || f.Type == "tfa_code"
	var u *model.User
	if secondFactor {
		u, err = service.AllService.TwoFactorService.CompleteLoginChallenge(f.Secret, f.Username, f.TfaCode, binding)
	} else if f.Password != "" {
		u = service.AllService.UserService.InfoByUsernamePassword(f.Username, f.Password)
	} else {
		u = &model.User{}
	}

	if err != nil || u == nil || u.Id == 0 {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "UsernameOrPasswordError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, response.TranslateMsg(c, "UsernameOrPasswordError"))
		return
	}

	if !service.AllService.UserService.CheckUserEnable(u) {
		response.Error(c, response.TranslateMsg(c, "UserDisabled"))
		return
	}
	if !secondFactor && service.AllService.TwoFactorService.EnabledForUser(u.Id) {
		challenge, err := service.AllService.TwoFactorService.CreateLoginChallenge(u, binding)
		if err != nil {
			response.Error(c, response.TranslateMsg(c, "SystemError"))
			return
		}
		c.JSON(http.StatusOK, apiResp.LoginRes{Type: "email_check", Secret: challenge, TfaType: "tfa_check", User: *(&apiResp.UserPayload{}).FromUser(u)})
		return
	}

	ut := service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		Client:   f.DeviceInfo.Type,
		DeviceId: f.Id,
		Uuid:     f.Uuid,
		Ip:       c.ClientIP(),
		Type:     model.LoginLogTypeAccount,
		Platform: f.DeviceInfo.Os,
	})
	if ut == nil {
		response.Error(c, response.TranslateMsg(c, "SystemError"))
		return
	}
	loginLimiter.RemoveAttempts(clientIp)

	c.JSON(http.StatusOK, apiResp.LoginRes{
		AccessToken: ut.Token,
		Type:        "access_token",
		User:        *(&apiResp.UserPayload{}).FromUser(u),
	})
}

// LoginOptions
// @Tags 登录
// @Summary 登录选项
// @Description 登录选项
// @Accept  json
// @Produce  json
// @Success 200 {object} []string
// @Failure 500 {object} response.ErrorResponse
// @Router /login-options [get]
func (l *Login) LoginOptions(c *gin.Context) {
	ops := service.AllService.OauthService.GetOauthProviders()
	if service.CurrentPolicy(&global.Config).SSO {
		ops = append(ops, model.OauthTypeWebauth)
	}
	oidcItems := make([]map[string]string, 0, len(ops))
	for _, v := range ops {
		oidcItems = append(oidcItems, map[string]string{"name": v})
	}
	common, err := json.Marshal(oidcItems)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "SystemError")+err.Error())
		return
	}
	var res []string
	res = append(res, "common-oidc/"+string(common))
	for _, v := range ops {
		res = append(res, "oidc/"+v)
	}
	c.JSON(http.StatusOK, res)
}

// Logout
// @Tags 登录
// @Summary 登出
// @Description 登出
// @Accept  json
// @Produce  json
// @Success 200 {string} string
// @Failure 500 {object} response.ErrorResponse
// @Router /logout [post]
// @Security token
func (l *Login) Logout(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	token, ok := c.Get("token")
	if ok {
		if err := service.AllService.UserService.LogoutContext(c.Request.Context(), u, token.(string)); err != nil {
			response.Error(c, response.TranslateMsg(c, "SystemError"))
			return
		}
	}
	c.JSON(http.StatusOK, nil)

}
