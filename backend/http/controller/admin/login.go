package admin

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/controller/api"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/request/admin"
	apiReq "github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/request/api"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response"
	adResp "github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response/admin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
)

type Login struct {
}

// Login 登录
// @Tags 登录
// @Summary 登录
// @Description 登录
// @Accept  json
// @Produce  json
// @Param body body admin.Login true "登录信息"
// @Success 200 {object} response.Response{data=adResp.LoginPayload}
// @Failure 500 {object} response.Response
// @Router /admin/login [post]
func (ct *Login) Login(c *gin.Context) {
	policy := service.CurrentPolicy(&global.Config)
	if !policy.Password {
		response.Fail(c, 101, response.TranslateMsg(c, "PwdLoginDisabled"))
		return
	}

	// 检查登录限制
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, _ := loginLimiter.CheckSecurityStatus(clientIp)
	if banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}

	f := &admin.Login{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), clientIp))
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}

	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), clientIp))
		response.Fail(c, 101, errList[0])
		return
	}

	secondFactor := f.Challenge != "" || f.TfaCode != ""
	// A valid one-time challenge already proves completion of the password and
	// CAPTCHA stage. It remains bound to this admin client and platform.
	if policy.WebCaptcha && !secondFactor {
		if !loginLimiter.ConsumeCaptcha(f.CaptchaId, f.Captcha) {
			loginLimiter.RecordFailedAttempt(clientIp)
			response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError"))
			return
		}
	}

	var u *model.User
	if secondFactor {
		u, err = service.AllService.TwoFactorService.CompleteLoginChallenge(f.Challenge, f.Username, f.TfaCode, service.TwoFactorChallengeBinding{Client: model.LoginLogClientWebAdmin, DeviceID: f.DeviceID, UUID: f.UUID, Platform: f.Platform})
	} else if f.Password != "" {
		u = service.AllService.UserService.InfoByUsernamePassword(f.Username, f.Password)
	} else {
		u = &model.User{}
	}

	if err != nil || u == nil || u.Id == 0 {
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "UsernameOrPasswordError", c.RemoteIP(), clientIp))
		loginLimiter.RecordFailedAttempt(clientIp)
		if policy.WebCaptcha {
			response.Fail(c, 110, response.TranslateMsg(c, "UsernameOrPasswordError"))
		} else {
			response.Fail(c, 101, response.TranslateMsg(c, "UsernameOrPasswordError"))
		}
		return
	}

	if !service.AllService.UserService.CheckUserEnable(u) {
		if policy.WebCaptcha {
			response.Fail(c, 110, response.TranslateMsg(c, "UserDisabled"))
			return
		}
		response.Fail(c, 101, response.TranslateMsg(c, "UserDisabled"))
		return
	}
	if !secondFactor && service.AllService.TwoFactorService.EnabledForUser(u.Id) {
		challenge, err := service.AllService.TwoFactorService.CreateLoginChallenge(u, service.TwoFactorChallengeBinding{Client: model.LoginLogClientWebAdmin, DeviceID: f.DeviceID, UUID: f.UUID, Platform: f.Platform})
		if err != nil {
			response.Fail(c, 101, response.TranslateMsg(c, "SystemError"))
			return
		}
		response.Success(c, gin.H{"requires_two_factor": true, "challenge": challenge})
		return
	}

	ut := service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		Client:   model.LoginLogClientWebAdmin,
		DeviceId: f.DeviceID,
		Uuid:     f.UUID,
		Ip:       clientIp,
		Type:     model.LoginLogTypeAccount,
		Platform: f.Platform,
	})
	if ut == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "SystemError"))
		return
	}

	// 登录成功，清除登录限制
	loginLimiter.RemoveAttempts(clientIp)
	responseLoginSuccess(c, u, ut.Token)
}
func (ct *Login) Captcha(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	policy := service.CurrentPolicy(&global.Config)
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, _ := loginLimiter.CheckSecurityStatus(clientIp)
	if banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}
	if !policy.WebCaptcha || !policy.Password {
		response.Fail(c, 101, response.TranslateMsg(c, "NoCaptchaRequired"))
		return
	}
	err, captcha := loginLimiter.RequireCaptcha()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError"))
		return
	}
	err, b64 := loginLimiter.DrawCaptcha(captcha.Content)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError"))
		return
	}
	response.Success(c, gin.H{
		"captcha": gin.H{
			"id":  captcha.Id,
			"b64": b64,
		},
	})
}

// Logout 登出
// @Tags 登录
// @Summary 登出
// @Description 登出
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/logout [post]
// @Security token
func (ct *Login) Logout(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	token, ok := c.Get("token")
	if ok {
		if err := service.AllService.UserService.LogoutContext(c.Request.Context(), u, token.(string)); err != nil {
			response.Fail(c, 101, response.TranslateMsg(c, "SystemError"))
			return
		}
	}
	response.Success(c, nil)
}

// LoginOptions
// @Tags 登录
// @Summary 登录选项
// @Description 登录选项
// @Accept  json
// @Produce  json
// @Success 200 {object} []string
// @Failure 500 {object} response.ErrorResponse
// @Router /admin/login-options [post]
func (ct *Login) LoginOptions(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	policy := service.CurrentPolicy(&global.Config)
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, _ := loginLimiter.CheckSecurityStatus(clientIp)
	if banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}
	ops := service.AllService.OauthService.GetOauthProviders()
	response.Success(c, gin.H{
		"ops":              ops,
		"register":         policy.Register,
		"need_captcha":     policy.WebCaptcha && policy.Password,
		"register_captcha": policy.WebCaptcha && policy.Register,
		"disable_pwd":      !policy.Password,
		"auto_oidc":        !policy.Password && len(ops) == 1,
	})
}

// OidcAuth
// @Tags Oauth
// @Summary OidcAuth
// @Description OidcAuth
// @Accept  json
// @Produce  json
// @Router /admin/oidc/auth [post]
func (ct *Login) OidcAuth(c *gin.Context) {
	// o := &api.Oauth{}
	// o.OidcAuth(c)
	f := &apiReq.OidcAuthRequest{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}

	err, state, verifier, nonce, url := service.AllService.OauthService.BeginAuth(f.Op)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, err.Error()))
		return
	}

	if err := service.AllService.OauthService.SetOauthCache(state, &service.OauthCacheItem{
		Action:     service.OauthActionTypeLogin,
		Op:         f.Op,
		Id:         f.Id,
		DeviceType: "webadmin",
		// DeviceOs: ct.Platform(c),
		DeviceOs: f.DeviceInfo.Os,
		Uuid:     f.Uuid,
		Verifier: verifier,
		Nonce:    nonce,
	}, 5*60); err != nil {
		response.Error(c, response.TranslateMsg(c, "OauthFailed"))
		return
	}

	response.Success(c, gin.H{
		"code": state,
		"url":  url,
	})
}

// OidcAuthQuery
// @Tags Oauth
// @Summary OidcAuthQuery
// @Description OidcAuthQuery
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response{data=adResp.LoginPayload}
// @Failure 500 {object} response.Response
// @Router /admin/oidc/auth-query [get]
func (ct *Login) OidcAuthQuery(c *gin.Context) {
	o := &api.Oauth{}
	u, ut := o.OidcAuthQueryPre(c)
	if ut == nil {
		return
	}
	responseLoginSuccess(c, u, ut.Token)
}

func responseLoginSuccess(c *gin.Context, u *model.User, token string) {
	lp := &adResp.LoginPayload{}
	lp.FromUser(u)
	lp.Token = token
	lp.RouteNames = service.AllService.UserService.RouteNames(u)
	response.Success(c, lp)
}
