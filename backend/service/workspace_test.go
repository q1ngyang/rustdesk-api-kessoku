package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/lib/lock"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	internalAuth "github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/auth"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestWorkspacePolicyRoundTrip(t *testing.T) {
	oldConfig, oldDB, oldLogger, oldAuth, oldLock, oldServices := Config, DB, Logger, Auth, Lock, AllService
	t.Cleanup(func() {
		Config, DB, Logger, Auth, Lock, AllService = oldConfig, oldDB, oldLogger, oldAuth, oldLock, oldServices
	})
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	if err = db.AutoMigrate(&model.SystemSetting{}, &model.AdminAuditEvent{}); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Auth: config.Auth{Enabled: true}}
	New(cfg, db, logrus.New(), lifecycleAuthManager(t), lock.NewLocal())
	s := AllService.SystemSettingService
	if err = s.Refresh(); err != nil {
		t.Fatal(err)
	}
	next, err := s.Get()
	if err != nil {
		t.Fatal(err)
	}
	stale := *next
	patch := func(raw string) error {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			t.Fatal(err)
		}
		return PatchWorkspace(next, fields, 1)
	}
	for _, v := range []string{`{"limit":5}`, `{"Limit":0}`, `{"Language":null}`, `{"Other":1}`, `{"Web":9999999}`, `{"LogDays":0}`, `{"Challenge":2}`, `{"ClientAPI":"invalid"}`, `{"ClientID":"localhost:0"}`} {
		if patch(v) == nil {
			t.Errorf("accepted %s", v)
		}
	}
	if err = patch(`{"Limit":2592000,"Client":2592000,"Web":5400}`); err != nil {
		t.Fatal(err)
	}
	save := func() {
		t.Helper()
		if err := s.UpdateContext(context.Background(), 1, "", next); err != nil {
			t.Fatal(err)
		}
		next, err = s.Get()
		if err != nil {
			t.Fatal(err)
		}
	}
	save()
	if err = s.UpdateContext(context.Background(), 1, "", &stale); !errors.Is(err, ErrPolicyConflict) {
		t.Fatalf("conflict: %v", err)
	}
	if len(next.WorkspaceJSON) > 80 || s.EffectiveLoginTTL(model.LoginLogClientWebAdmin) != 90*time.Minute || s.EffectiveLoginTTL(model.LoginLogClientNative) != 720*time.Hour {
		t.Fatal(next.WorkspaceJSON)
	}
	old, err := currentManager().IssueAccessTokenWithTTL(42, 1, 720*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err = patch(`{"Limit":604800,"Client":604800,"Web":604800}`); err != nil {
		t.Fatal(err)
	}
	save()
	if next.WorkspaceJSON != "{}" {
		t.Fatal(next.WorkspaceJSON)
	}
	restarted := new(SystemSettingService)
	if err = restarted.Refresh(); err != nil {
		t.Fatal(err)
	}
	manager := restarted.state.Load().auth
	if manager.MaximumTTL() != 168*time.Hour {
		t.Fatal(manager.MaximumTTL())
	}
	if _, err = manager.VerifyAccessToken(old.Token, internalAuth.VerifyOptions{Audience: internalAuth.APIAudience}); err != nil {
		t.Fatal(err)
	}
	if _, err = manager.IssueAccessTokenWithTTL(42, 1, 720*time.Hour); err == nil {
		t.Fatal("invalid duration after restore")
	}
}

func TestPolicyOverridesKeepOtherDeploymentDefaults(t *testing.T) {
	old := Config
	t.Cleanup(func() { Config = old })
	Config = &config.Config{Auth: config.Auth{Enabled: true}}
	record := defaultSystemSetting()
	record.WebLoginHours = 12
	if err := PatchWorkspace(record, map[string]json.RawMessage{"LogDays": json.RawMessage("30")}, 1); err != nil {
		t.Fatal(err)
	}
	Config.App.Register = true
	got, err := WorkspaceFor(record)
	if err != nil || !got.Register || got.LogDays != 30 || got.Web != 43200 {
		t.Fatalf("lost deployment defaults or existing overrides: %+v %v", got, err)
	}
}

func TestWorkspacePreservesFractionalDeploymentLifetime(t *testing.T) {
	old := Config
	t.Cleanup(func() { Config = old })
	for _, d := range []time.Duration{90 * time.Minute, 10 * time.Minute, 3617 * time.Second} {
		Config = &config.Config{Auth: config.Auth{Enabled: true, AccessTokenTTL: d}}
		p, err := WorkspaceFor(defaultSystemSetting())
		if err != nil || p.Web != int64(d/time.Second) || p.Client != p.Web {
			t.Fatalf("deployment %v: got %d, %d: %v", d, p.Web, p.Client, err)
		}
	}
}

func TestWorkspaceSessionSelection(t *testing.T) {
	p := WorkspacePolicy{Default: 901, Web: 5400, Client: 86400}
	for client, seconds := range map[string]int64{"": 901, "other": 901, "webadmin": 5400, "webclient": 5400, "client": 86400, "app": 86400} {
		if got := p.loginDuration(client); got != time.Duration(seconds)*time.Second {
			t.Errorf("%q got %v", client, got)
		}
	}
}

func TestWebCaptchaOverridesAndLockout(t *testing.T) {
	old := Config
	t.Cleanup(func() { Config = old })
	Config = &config.Config{Auth: config.Auth{Enabled: true}}
	record := defaultSystemSetting()
	record.WorkspaceJSON = `{"Ban":0,"Captcha":3}`
	got, err := WorkspaceFor(record)
	if err != nil || !got.WebCaptcha || got.Ban != 10 || got.Captcha != 3 {
		t.Fatal(got, err)
	}
	if e := PatchWorkspace(record, map[string]json.RawMessage{"WebCaptcha": json.RawMessage("false")}, 1); e != nil {
		t.Fatal(e)
	}
	got, err = WorkspaceFor(record)
	if err != nil || got.WebCaptcha || got.Ban != 10 || got.Captcha != 3 {
		t.Fatal(got, err)
	}
	for _, raw := range []string{"0", "null", "-1"} {
		if PatchWorkspace(record, map[string]json.RawMessage{"Ban": json.RawMessage(raw)}, 1) == nil {
			t.Fatal("unbounded password failures")
		}
	}
}
