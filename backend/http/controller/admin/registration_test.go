package admin

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/utils"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRegistrationRequiresEmailAndSingleUseChallenge(t *testing.T) {
	oldLimiter := global.LoginLimiter
	t.Cleanup(func() { global.LoginLimiter = oldLimiter })
	global.LoginLimiter = utils.NewLoginLimiter(utils.SecurityPolicy{CaptchaThreshold: -1, BanThreshold: 3})
	oldSettings, oldPath := global.Config.App, global.Config.Gin.ResourcesPath
	oldL, oldT, oldV := global.Logger, global.Localizer, global.Validator
	oldCfg, oldDB, oldService := service.Config, service.DB, service.AllService
	t.Cleanup(func() {
		global.Config.App, global.Config.Gin.ResourcesPath = oldSettings, oldPath
		global.Logger, global.Localizer, global.Validator = oldL, oldT, oldV
		service.Config, service.DB, service.AllService = oldCfg, oldDB, oldService
	})
	global.Config.App.Register = true
	global.Config.App.RegisterStatus = 2
	global.Config.Gin.ResourcesPath = "../../../../resources"
	global.Logger = logrus.New()
	global.ApiInitValidator()
	global.InitI18n()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	if err = db.AutoMigrate(&model.User{}, &model.SystemSetting{}, &model.Oauth{}); err != nil {
		t.Fatal(err)
	}
	service.Config, service.DB, service.AllService = &global.Config, db, &service.Service{UserService: &service.UserService{}, LdapService: &service.LdapService{}}
	err, challenge := registrationChallenges.RequireCaptcha()
	if err != nil {
		t.Fatal(err)
	}
	submit := func(name, email, code string) bool {
		body, _ := json.Marshal(gin.H{"username": name, "email": email, "password": "registration-test-only", "confirm_password": "registration-test-only", "captcha_id": challenge.Id, "captcha": code})
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest("POST", "/register", bytes.NewReader(body))
		ctx.Request.Header.Set("Accept-Language", "en")
		new(User).Register(ctx)
		var resp struct {
			Code int
			Data struct {
				Pending bool `json:"pending_approval"`
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Code == 0 && resp.Data.Pending
	}
	for _, email := range []string{"", "invalid"} {
		if submit("invalid", email, challenge.Answer) {
			t.Fatal("invalid email accepted")
		}
	}
	if submit("invalid", "invalid@example.org", "bad") {
		t.Fatal("wrong answer accepted")
	}
	if submit("reused", "reuse@example.org", challenge.Answer) {
		t.Fatal("failed attempt did not consume the challenge")
	}
	err, challenge = registrationChallenges.RequireCaptcha()
	if err != nil {
		t.Fatal(err)
	}
	if !submit("valid", "reg@example.org", challenge.Answer) {
		t.Fatal("valid submission rejected")
	}
	if submit("duplicate", "duplicate@example.org", challenge.Answer) {
		t.Fatal("challenge reused")
	}
	var users []model.User
	if err := db.Find(&users).Error; err != nil || len(users) != 1 || users[0].Email != "reg@example.org" || users[0].Status != model.COMMON_STATUS_DISABLED {
		t.Fatal("unexpected registration result")
	}
	settings := &service.SystemSettingService{}
	service.AllService.SystemSettingService = settings
	options := func(want bool) {
		t.Helper()
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		ctx.Request = httptest.NewRequest("GET", "/login-options", nil)
		new(Login).LoginOptions(ctx)
		var answer struct{ Data map[string]any }
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || answer.Data["need_captcha"] != want || answer.Data["register_captcha"] != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected login policy %v %v", answer, err)
		}
	}
	options(true)
	record, err := settings.Get()
	if err != nil {
		t.Fatal(err)
	}
	if err := service.PatchWorkspace(record, map[string]json.RawMessage{"WebCaptcha": json.RawMessage("false")}, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(record).Error; err != nil {
		t.Fatal(err)
	}
	if err := settings.Refresh(); err != nil {
		t.Fatal(err)
	}
	options(false)
	if submit("nomail", "", "") || !submit("emailonly", "only@example.org", "") {
		t.Fatal("email requirement changed with image-code switch")
	}

}

func TestPasswordSignInChallengeAndLockout(t *testing.T) {
	oldConfig, oldL, oldV, oldT, oldLimiter := global.Config, global.Logger, global.Validator, global.Localizer, global.LoginLimiter
	oldC, oldService := service.Config, service.AllService
	t.Cleanup(func() {
		global.Config, global.Logger, global.Validator, global.Localizer, global.LoginLimiter = oldConfig, oldL, oldV, oldT, oldLimiter
		service.Config, service.AllService = oldC, oldService
	})
	global.Config.App.DisablePwdLogin = false
	global.Config.Gin.ResourcesPath = "../../../../resources"
	global.Logger = logrus.New()
	global.ApiInitValidator()
	global.InitI18n()
	service.Config = &global.Config
	service.AllService = nil
	limiter := utils.NewLoginLimiter(utils.SecurityPolicy{CaptchaThreshold: -1, BanThreshold: 2})
	global.LoginLimiter = limiter
	limiter.RegisterProvider(utils.B64StringCaptchaProvider{})
	err, item := limiter.RequireCaptcha()
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"not-a-code", item.Answer} {
		payload, _ := json.Marshal(gin.H{"username": "fixture", "captcha_id": item.Id, "captcha": code})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/login", bytes.NewReader(payload))
		new(Login).Login(c)
		var reply struct{ Code int }
		if json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Code != 101 {
			t.Fatal("challenge must be single-use")
		}
		if banned, _ := limiter.CheckSecurityStatus(c.ClientIP()); banned != (code == item.Answer) {
			t.Fatal("attempts were not counted")
		}
	}
}
