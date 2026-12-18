package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	auth "github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/auth"
	"net"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// WorkspacePolicy is the explicit allowlist for runtime edits. It contains
// neither filesystem paths nor service credentials. Durations are seconds.
type WorkspacePolicy struct {
	ClientID         string
	ClientAPI        string
	Limit            int64
	Default          int64
	Web              int64
	Client           int64
	Connection       int64
	Register         bool
	Approval         bool
	Password         bool
	SSO              bool
	WebCaptcha       bool
	Captcha          int
	Ban              int
	Window           int
	Duration         int
	Factor           bool
	Issuer           string
	Challenge        int64
	Language         string
	ImageBytes       int64
	Legacy           int64
	Personal         bool
	LogSize          int
	LogCount         int
	LogDays          int
	LogCompress      bool
	LogLocal         bool
	LogCaller        bool
	LogLevel         string
	ControlTimeoutMS int64
	ControlBytes     int64
	ControlReadOnly  bool
}
type activeWorkspace struct {
	runtime  *config.Config
	control  *StarryControlService
	policy   WorkspacePolicy
	auth     *auth.Manager
	revision uint64
}

func deploymentPolicy(c *config.Config) WorkspacePolicy {
	if c == nil {
		c = &config.Config{}
	}
	d, m := c.App.TokenExpire, c.App.TokenExpire
	if c.Auth.Enabled {
		d = c.Auth.EffectiveAccessTokenTTL()
		m = c.Auth.EffectiveMaximumTokenTTL()
	}
	if d <= 0 {
		d = 7 * 24 * time.Hour
	}
	if m <= 0 {
		m = 7 * 24 * time.Hour
	}
	p := WorkspacePolicy{
		ClientID: strings.TrimSpace(c.Rustdesk.IdServer), ClientAPI: strings.TrimSpace(c.Rustdesk.ApiServer),
		Limit: int64(m / time.Second), Default: int64(d / time.Second), Web: int64(d / time.Second), Client: int64(d / time.Second),
		Connection: int64(c.WebClient.EffectiveConnectionTokenTTL() / time.Second), Register: c.App.Register, Approval: c.App.RegisterStatus == 2,
		Password: !c.App.DisablePwdLogin, SSO: c.App.WebSso, WebCaptcha: true, Captcha: c.App.CaptchaThreshold, Ban: c.App.BanThreshold, Window: 600, Duration: 1800,
		Factor: c.TwoFactor.Enabled, Issuer: c.TwoFactor.Issuer, Challenge: int64(c.TwoFactor.EffectiveChallengeTTL() / time.Second),
		Language: c.Lang, ImageBytes: c.Media.MaxImageBytes, Legacy: c.Rustdesk.LegacyOnlineTimeoutSeconds, Personal: c.Rustdesk.Personal == 1,
		LogSize: c.Logger.MaxSizeMB, LogCount: c.Logger.MaxBackups, LogDays: c.Logger.MaxAgeDays, LogCompress: c.Logger.Compress,
		LogLocal: c.Logger.LocalTime, LogCaller: c.Logger.ReportCaller, LogLevel: c.Logger.Level,
		ControlTimeoutMS: max(1, c.ServerControl.Timeout().Milliseconds()), ControlBytes: c.ServerControl.MaxResponseBytes(), ControlReadOnly: c.ServerControl.ReadOnly,
	}
	if p.Ban == 0 {
		p.Ban = 10
	}
	if p.ImageBytes == 0 {
		p.ImageBytes = 1 << 20
	}
	if p.LogSize == 0 {
		p.LogSize = 20
	}
	if p.LogCount == 0 {
		p.LogCount = 5
	}
	if p.LogDays == 0 {
		p.LogDays = 14
	}
	if p.LogLevel == "" {
		p.LogLevel = "debug"
	}
	if p.Language == "" {
		p.Language = "en"
	}
	return p
}

type SystemSettingService struct {
	// PrepareWeb reserves a listener before the transaction, and returns a
	// commit/abort callback that cannot fail after the row is committed.
	PrepareWeb  func(config.WebClient) (func(bool), error)
	ReloadFleet func(*StarryControlService)
	publishMu   sync.Mutex
	state       atomic.Pointer[activeWorkspace]
	OnChange    func(WorkspacePolicy)
}

func CurrentPolicy(c *config.Config) WorkspacePolicy {
	if c == Config && AllService != nil && AllService.SystemSettingService != nil {
		if v := AllService.SystemSettingService.state.Load(); v != nil {
			return v.policy
		}
	}
	return deploymentPolicy(c)
}
func currentManager() *auth.Manager {
	if AllService != nil && AllService.SystemSettingService != nil {
		if v := AllService.SystemSettingService.state.Load(); v != nil {
			return v.auth
		}
	}
	return Auth
}
func WorkspaceFor(s *model.SystemSetting) (WorkspacePolicy, error) {
	p := deploymentPolicy(Config)
	if s.WorkspaceJSON != "" {
		err := json.Unmarshal([]byte(s.WorkspaceJSON), &p)
		// Old saved policies used 0 to disable the ban. Keep a finite lockout
		// even when the operator opts out of interactive challenges.
		if p.Ban == 0 {
			p.Ban = 10
		}
		return p, err
	}
	// Preserve effective legacy sessions, including sub-hour configurations.
	legacy := func(hours uint) int64 {
		if hours == 0 || int64(hours) > p.Limit/3600 || (p.Default%3600 != 0 && hours == configuredDefaultLoginHours()) {
			return min(p.Default, p.Limit)
		}
		return int64(hours) * 3600
	}
	p.Web = legacy(s.WebLoginHours)
	p.Client = legacy(s.ClientLoginHours)
	return p, nil
}
func (p WorkspacePolicy) loginDuration(client string) time.Duration {
	seconds := p.Default
	if model.IsNativeLoginClient(client) {
		seconds = p.Client
	} else if client == model.LoginLogClientWebAdmin || client == model.LoginLogClientWeb {
		seconds = p.Web
	}
	return time.Duration(seconds) * time.Second
}
func WorkspaceDefaults() WorkspacePolicy { return deploymentPolicy(Config) }
func (w WorkspacePolicy) validate() error {
	defaultProfile := WorkspaceDefaults()
	if w.ClientID != defaultProfile.ClientID {
		host, port, err := net.SplitHostPort(w.ClientID)
		n, e := strconv.ParseUint(port, 10, 16)
		if err != nil || e != nil || n == 0 || host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\?#@\r\n\t\x00") {
			return errors.New("invalid client ID server")
		}
	}
	if w.ClientAPI != defaultProfile.ClientAPI {
		u, err := url.Parse(w.ClientAPI)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.Path != "" && u.Path != "/" {
			return errors.New("invalid client API server")
		}
		if u.Port() != "" {
			if n, e := strconv.ParseUint(u.Port(), 10, 16); e != nil || n == 0 {
				return errors.New("invalid client API server")
			}
		}
	}
	if w.ControlTimeoutMS < 1 || w.ControlTimeoutMS > 30000 || w.ControlBytes < 1 || w.ControlBytes > config.MaxStarryControlPayloadBytes {
		return errors.New("invalid control limits")
	}
	if w.Limit < 1 || w.Limit > 9223372036 || w.Default < 1 || w.Default > w.Limit || w.Web < 1 || w.Web > w.Limit || w.Client < 1 || w.Client > w.Limit {
		return errors.New("invalid login duration")
	}
	if w.Connection < 1 || w.Connection > 3600 || (Config != nil && RuntimeConfig(Config).WebClient.Enabled() && w.Connection > w.Limit) {
		return errors.New("invalid connection duration")
	}
	if w.Window < 60 || w.Duration < 60 || w.Window > 86400 || w.Duration > 86400 || w.Captcha < -1 || w.Captcha > 1000 || w.Ban < 1 || w.Ban > 1000 {
		return errors.New("invalid login limits")
	}
	if w.Challenge < 60 || w.Challenge > 600 || (w.Factor && strings.TrimSpace(w.Issuer) == "") || len(w.Issuer) > 80 || strings.ContainsAny(w.Issuer, "\r\n\x00") {
		return errors.New("invalid verification policy")
	}
	if w.ImageBytes < 1 || w.ImageBytes > 1<<20 || (w.Legacy != 0 && (w.Legacy < 60 || w.Legacy > 360)) {
		return errors.New("invalid upload or device limit")
	}
	if !slices.Contains([]string{"zh-CN", "zh-TW", "en", "ja", "ko", "fr", "es", "ru"}, w.Language) {
		return errors.New("invalid language")
	}
	if !slices.Contains([]string{"debug", "info", "warn", "warning", "error", "trace", "fatal", "panic"}, w.LogLevel) || w.LogSize < 1 || w.LogSize > 1024 || w.LogCount < 1 || w.LogCount > 100 || w.LogDays < 1 || w.LogDays > 3650 {
		return errors.New("invalid rotation policy")
	}
	return nil
}
func PatchWorkspace(s *model.SystemSetting, patch map[string]json.RawMessage, actor uint) error {
	p, err := WorkspaceFor(s)
	if err != nil {
		return err
	}
	before := p
	defaults := policyValues(WorkspaceDefaults())
	for k, v := range patch {
		if _, ok := defaults[k]; !ok || len(v) > 512 || string(bytes.TrimSpace(v)) == "null" {
			return errors.New("invalid workspace value")
		}
		data, _ := json.Marshal(map[string]json.RawMessage{k: v})
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&p); err != nil {
			return fmt.Errorf("invalid setting %s", k)
		}
	}
	if err = p.validate(); err != nil {
		return err
	}
	if Config != nil && Config.ServerControl.ReadOnly && !p.ControlReadOnly {
		return errors.New("read-only deployment")
	}
	if !p.Password && before.Password {
		var n int64
		if DB.Model(&model.UserThird{}).Where("user_id = ? AND op IN (?)", actor, DB.Model(&model.Oauth{}).Select("op")).Count(&n).Error != nil || n == 0 {
			return errors.New("link a working external login first")
		}
	}
	if p.Factor && (AllService == nil || AllService.TwoFactorService == nil || AllService.TwoFactorService.aead == nil) {
		return errors.New("two-factor service is not configured")
	}
	if !p.Factor && before.Factor {
		var n int64
		if DB.Model(&model.UserTwoFactor{}).Where("enabled = ?", true).Count(&n).Error != nil || n > 0 {
			return errors.New("existing accounts still use two-factor authentication")
		}
	}
	if before.Limit != p.Limit {
		history, err := priorLimits(s)
		if err != nil {
			return err
		}
		now := time.Now().Unix()
		keep := history[:0]
		for _, w := range history {
			if w.Until+w.Seconds >= now {
				keep = append(keep, w)
			}
		}
		if len(keep) > 0 && keep[len(keep)-1].Until == now {
			keep[len(keep)-1].Seconds = max(keep[len(keep)-1].Seconds, before.Limit)
		} else {
			keep = append(keep, auth.LifetimeWindow{Until: now, Seconds: before.Limit})
		}
		b, _ := json.Marshal(keep)
		s.LimitHistory = string(b)
	}
	// Store only explicit differences. An empty object marks a migrated
	// record and prevents the hours-only compatibility fields taking over.
	values := policyValues(p)
	for k, v := range values {
		if bytes.Equal(v, defaults[k]) {
			delete(values, k)
		}
	}
	if s.WorkspaceJSON != "" {
		var original map[string]json.RawMessage
		if err = json.Unmarshal([]byte(s.WorkspaceJSON), &original); err != nil {
			return err
		}
		if linked, ok := original["Services"]; ok {
			values["Services"] = linked
		}
	}
	b, _ := json.Marshal(values)
	s.WorkspaceJSON = string(b)
	s.WebLoginHours = uint(max(1, p.Web/3600))
	s.ClientLoginHours = uint(max(1, p.Client/3600))
	return nil
}
func policyValues(p WorkspacePolicy) map[string]json.RawMessage {
	b, _ := json.Marshal(p)
	var values map[string]json.RawMessage
	_ = json.Unmarshal(b, &values)
	return values
}
func priorLimits(s *model.SystemSetting) (h []auth.LifetimeWindow, err error) {
	if s.LimitHistory != "" {
		err = json.Unmarshal([]byte(s.LimitHistory), &h)
	}
	return
}
func (s *SystemSettingService) Refresh() error {
	record, err := s.Get()
	if err != nil {
		return err
	}
	return s.publish(record)
}
func (s *SystemSettingService) publish(record *model.SystemSetting) error {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	old := s.state.Load()
	if old != nil && old.revision >= record.Revision {
		return nil
	}
	finish, err := s.prepare(record, record.Revision)
	if err != nil {
		return err
	}
	finish(true)
	return nil
}

// Called with publishMu held. Prepare every fallible dependency first,
// then swap the entire runtime state once, after a successful database CAS.
func (s *SystemSettingService) prepare(record *model.SystemSetting, revision uint64) (func(bool), error) {
	p, err := WorkspaceFor(record)
	if err != nil {
		return nil, err
	}
	if record.WorkspaceJSON != "" {
		if err = p.validate(); err != nil {
			return nil, err
		}
	}
	history, err := priorLimits(record)
	if err != nil {
		return nil, err
	}
	linked, err := serviceHistory(record)
	if err != nil {
		return nil, err
	}
	base := Config
	if base == nil {
		base = &config.Config{}
	}
	runtime, err := linked.resolve(base)
	if err != nil {
		return nil, err
	}
	if runtime.WebClient.Enabled() && p.Connection > p.Limit {
		return nil, linkErr("LinkWeb", "Connection")
	}
	old := s.state.Load()
	previous := base
	var control *StarryControlService
	if AllService != nil {
		control = AllService.StarryControlService
	}
	if old != nil {
		previous = old.runtime
		control = old.control
	}
	changed := !reflect.DeepEqual(previous.ServerControl, runtime.ServerControl)
	if changed {
		if err = runtime.ServerControl.Validate(); err != nil {
			return nil, linkErr("LinkCenter", "Instances")
		}
		control = NewStarryControlService(runtime, Logger, Auth)
	}
	if linked.Current.Directory != nil {
		if err = runtime.Ldap.Validate(); err != nil {
			return nil, linkErr("LinkInvalid", "Directory")
		}
	}
	if linked.Current.Client != nil {
		if err = verifyClientLinks(previous, runtime, p); err != nil {
			return nil, err
		}
	}
	runtime.WebClient.ConnectionTokenTTL = time.Duration(p.Connection) * time.Second
	manager := Auth.WithLifetime(time.Duration(p.Limit)*time.Second, history)
	var web func(bool)
	if s.PrepareWeb != nil && previous.WebClient.Enabled() != runtime.WebClient.Enabled() {
		web, err = s.PrepareWeb(runtime.WebClient)
		if err != nil {
			return nil, linkErr("LinkListen", "Mode")
		}
	}
	return func(commit bool) {
		if commit {
			s.state.Store(&activeWorkspace{policy: p, auth: manager, revision: revision, runtime: runtime, control: control})
		}
		if web != nil {
			web(commit)
		}
		if !commit {
			return
		}
		if changed && s.ReloadFleet != nil {
			s.ReloadFleet(control)
		}
		if s.OnChange != nil && (old == nil || old.policy != p) {
			s.OnChange(p)
		}
	}, nil
}

var ErrPolicyConflict = errors.New("settings changed; reload and retry")
