package admin

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
)

type Config struct {
}

// brandingForm deliberately excludes persistence metadata such as id and
// timestamps.  Binding the database model made a GET response impossible to
// POST back because its serialized timestamp format is not a request format.
type brandingForm struct {
	AdminTitle                  string            `json:"admin_title"`
	AdminSubtitle               string            `json:"admin_subtitle"`
	BrandLogoLightURL           string            `json:"brand_logo_light_url"`
	BrandLogoDarkURL            string            `json:"brand_logo_dark_url"`
	BrandIconLightURL           string            `json:"brand_icon_light_url"`
	BrandIconDarkURL            string            `json:"brand_icon_dark_url"`
	LoginBackgroundLightURL     string            `json:"login_background_light_url"`
	LoginBackgroundDarkURL      string            `json:"login_background_dark_url"`
	WebClientBackgroundLightURL string            `json:"web_client_background_light_url"`
	WebClientBackgroundDarkURL  string            `json:"web_client_background_dark_url"`
	LoginKicker                 string            `json:"login_kicker"`
	LoginHeading                string            `json:"login_heading"`
	LoginCopy                   string            `json:"login_copy"`
	FooterHTML                  string            `json:"footer_html"`
	LoginCustomHTML             string            `json:"login_custom_html"`
	LoginCustomCSS              string            `json:"login_custom_css"`
	WebClientTitle              string            `json:"web_client_title"`
	ServerInstanceNames         map[string]string `json:"server_instance_names"`
}

func (form *brandingForm) model() *model.BrandingSetting {
	instanceNames, _ := json.Marshal(form.ServerInstanceNames)
	return &model.BrandingSetting{
		AdminTitle: form.AdminTitle, AdminSubtitle: form.AdminSubtitle,
		BrandLogoLightURL: form.BrandLogoLightURL, BrandLogoDarkURL: form.BrandLogoDarkURL,
		BrandIconLightURL: form.BrandIconLightURL, BrandIconDarkURL: form.BrandIconDarkURL,
		LoginBackgroundLightURL: form.LoginBackgroundLightURL, LoginBackgroundDarkURL: form.LoginBackgroundDarkURL,
		WebClientBackgroundLightURL: form.WebClientBackgroundLightURL, WebClientBackgroundDarkURL: form.WebClientBackgroundDarkURL,
		LoginKicker: form.LoginKicker, LoginHeading: form.LoginHeading, LoginCopy: form.LoginCopy,
		FooterHTML: form.FooterHTML, LoginCustomHTML: form.LoginCustomHTML, LoginCustomCSS: form.LoginCustomCSS,
		WebClientTitle: form.WebClientTitle, ServerInstanceNamesJSON: string(instanceNames),
	}
}

// AppConfig APP服务配置
// @Tags ADMIN
// @Summary APP服务配置
// @Description APP服务配置
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/config/app [get]
// @Security token
func (co *Config) AppConfig(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	web := service.RuntimeConfig(&global.Config).WebClient
	publicOrigin, apiOrigin := "", ""
	if web.Enabled() {
		publicOrigin, apiOrigin = web.PublicOrigin, web.APIOrigin
	}
	response.Success(c, &gin.H{
		"web_client_mode":          web.EffectiveMode(),
		"web_client_public_origin": publicOrigin,
		"web_client_api_origin":    apiOrigin,
	})
}

// AdminConfig ADMIN服务配置
// @Tags ADMIN
// @Summary ADMIN服务配置
// @Description ADMIN服务配置
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/config/admin [get]
// @Security token
func (co *Config) AdminConfig(c *gin.Context) {

	u := &model.User{}
	token := c.GetHeader("api-token")
	if token != "" {
		u, _ = service.AllService.UserService.InfoByAccessTokenContext(c.Request.Context(), token)
		if !service.AllService.UserService.CheckUserEnable(u) {
			u.Id = 0
		}
	}

	if u.Id == 0 {
		branding := service.AllService.BrandingService.Public()
		response.Success(c, &gin.H{
			"language": service.CurrentPolicy(&global.Config).Language,
			"title":    branding.AdminTitle,
			"branding": branding,
		})
		return
	}

	hello := defaultAnnouncement()
	branding := service.AllService.BrandingService.Public()
	teamHello := ""
	hide := false
	if system, err := service.AllService.SystemSettingService.Get(); err == nil {
		hide = system.AnnouncementMode == "hidden"
		if hide {
			hello = ""
		} else if system.AnnouncementMode != "default" && system.Announcement != "" {
			hello = system.Announcement
		}
		// Team content is never included in a personal account response.
		if role := u.EffectiveRole(); role == model.UserRoleAdmin || role == model.UserRoleSuperAdmin {
			switch system.TeamAnnouncementMode {
			case "hidden":
			case "custom":
				teamHello = system.TeamAnnouncement
			default:
				teamHello = hello
			}
		}
	}
	//replace {{username}} to username
	hello = strings.Replace(hello, "{{username}}", u.Username, -1)
	response.Success(c, &gin.H{
		"language":   service.CurrentPolicy(&global.Config).Language,
		"title":      branding.AdminTitle,
		"hello":      hello,
		"team_hello": strings.ReplaceAll(teamHello, "{{username}}", u.Username),
		"branding":   branding,
	})
}

func (co *Config) Branding(c *gin.Context) {
	response.Success(c, service.AllService.BrandingService.Public())
}

func (co *Config) UpdateBranding(c *gin.Context) {
	form := &brandingForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	actor := service.AllService.UserService.CurUser(c)
	if err := service.AllService.BrandingService.UpdateContext(c.Request.Context(), actor.Id, controlRequestID(c), form.model()); err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	response.Success(c, nil)
}

type systemSettingForm struct {
	TeamAnnouncement          *string                    `json:"team_announcement"`
	TeamAnnouncementMode      *string                    `json:"team_announcement_mode"`
	Revision                  *uint64                    `json:"revision"`
	Workspace                 map[string]json.RawMessage `json:"workspace"`
	AnnouncementMode          *string                    `json:"announcement_mode"`
	Announcement              *string                    `json:"announcement"`
	GeoIPEnabled              *bool                      `json:"geoip_enabled"`
	GeoIPCityURL              *string                    `json:"geoip_city_url"`
	GeoIPCountryURL           *string                    `json:"geoip_country_url"`
	GeoIPASNURL               *string                    `json:"geoip_asn_url"`
	GeoIPUpdateHours          *uint                      `json:"geoip_update_hours"`
	WebLoginHours             *uint                      `json:"web_login_hours"`
	ClientLoginHours          *uint                      `json:"client_login_hours"`
	UserTokenRetentionDays    *uint                      `json:"user_token_retention_days"`
	LoginLogRetentionDays     *uint                      `json:"login_log_retention_days"`
	AuditConnRetentionDays    *uint                      `json:"audit_conn_retention_days"`
	AuditFileRetentionDays    *uint                      `json:"audit_file_retention_days"`
	ControlAuditRetentionDays *uint                      `json:"control_audit_retention_days"`
}

func (co *Config) SystemSettings(c *gin.Context) {
	setting, err := service.AllService.SystemSettingService.Get()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	setting.GeoIPUpdating = service.AllService.GeoIPService.IsUpdating()
	policy, err := service.WorkspaceFor(setting)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	response.Success(c, struct {
		*model.SystemSetting
		Deployment          service.DeploymentSummary `json:"deployment"`
		Workspace           service.WorkspacePolicy   `json:"workspace"`
		Defaults            service.WorkspacePolicy   `json:"defaults"`
		WebEnabled          bool                      `json:"web_enabled"`
		FileLogs            bool                      `json:"file_logs"`
		Address             string                    `json:"address"`
		WebAddress          string                    `json:"web_address"`
		DefaultAnnouncement string                    `json:"default_announcement"`
	}{setting, service.WorkspaceDeployment(), policy, service.WorkspaceDefaults(), service.RuntimeConfig(&global.Config).WebClient.Enabled(), global.Config.Logger.Path != "", policy.ClientID, service.RuntimeConfig(&global.Config).WebClient.PublicOrigin, defaultAnnouncement()})
}

func (co *Config) UpdateSystemSettings(c *gin.Context) {
	form := &systemSettingForm{}
	if err := c.ShouldBindJSON(form); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	actor := service.AllService.UserService.CurUser(c)
	next, err := service.AllService.SystemSettingService.Get()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	if form.Revision != nil && *form.Revision != next.Revision {
		response.Fail(c, 409, "settings_revision_conflict")
		return
	}
	if form.TeamAnnouncementMode != nil {
		next.TeamAnnouncementMode = *form.TeamAnnouncementMode
	}
	if form.TeamAnnouncement != nil {
		next.TeamAnnouncement = *form.TeamAnnouncement
	}
	if form.AnnouncementMode != nil {
		next.AnnouncementMode = *form.AnnouncementMode
	}
	if len(form.Workspace) > 0 && (form.Revision == nil || form.WebLoginHours != nil || form.ClientLoginHours != nil) {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if next.WorkspaceJSON != "" && (form.WebLoginHours != nil || form.ClientLoginHours != nil) {
		form.Workspace = map[string]json.RawMessage{}
		for k, n := range map[string]*uint{"Web": form.WebLoginHours, "Client": form.ClientLoginHours} {
			if n != nil {
				if *n > 2562047 {
					response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
					return
				}
				form.Workspace[k], _ = json.Marshal(*n * 3600)
			}
		}
	}
	if len(form.Workspace) > 0 {
		if err := service.PatchWorkspace(next, form.Workspace, actor.Id); err != nil {
			response.Fail(c, 101, err.Error())
			return
		}
	}
	previousGeoEnabled, previousCityURL, previousCountryURL, previousASNURL := next.GeoIPEnabled, next.GeoIPCityURL, next.GeoIPCountryURL, next.GeoIPASNURL
	if form.Announcement != nil {
		next.Announcement = *form.Announcement
	}
	if form.GeoIPEnabled != nil {
		next.GeoIPEnabled = *form.GeoIPEnabled
	}
	if form.GeoIPCityURL != nil {
		next.GeoIPCityURL = *form.GeoIPCityURL
	}
	if form.GeoIPCountryURL != nil {
		next.GeoIPCountryURL = *form.GeoIPCountryURL
	}
	if form.GeoIPASNURL != nil {
		next.GeoIPASNURL = *form.GeoIPASNURL
	}
	if form.GeoIPUpdateHours != nil {
		next.GeoIPUpdateHours = *form.GeoIPUpdateHours
	}
	if form.WebLoginHours != nil {
		next.WebLoginHours = *form.WebLoginHours
	}
	if form.ClientLoginHours != nil {
		next.ClientLoginHours = *form.ClientLoginHours
	}
	if form.UserTokenRetentionDays != nil {
		next.UserTokenRetentionDays = *form.UserTokenRetentionDays
	}
	if form.LoginLogRetentionDays != nil {
		next.LoginLogRetentionDays = *form.LoginLogRetentionDays
	}
	if form.AuditConnRetentionDays != nil {
		next.AuditConnRetentionDays = *form.AuditConnRetentionDays
	}
	if form.AuditFileRetentionDays != nil {
		next.AuditFileRetentionDays = *form.AuditFileRetentionDays
	}
	if form.ControlAuditRetentionDays != nil {
		next.ControlAuditRetentionDays = *form.ControlAuditRetentionDays
	}
	if err := service.AllService.SystemSettingService.UpdateContext(c.Request.Context(), actor.Id, controlRequestID(c), next); err != nil {
		if err == service.ErrPolicyConflict {
			response.Fail(c, 409, "settings_revision_conflict")
			return
		}
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	if next.GeoIPEnabled && (!previousGeoEnabled || next.GeoIPCityURL != previousCityURL || next.GeoIPCountryURL != previousCountryURL || next.GeoIPASNURL != previousASNURL) {
		service.AllService.GeoIPService.TriggerUpdate()
	}
	response.Success(c, nil)
}

func (co *Config) UpdateGeoIPDatabase(c *gin.Context) {
	started := service.AllService.GeoIPService.TriggerUpdate()
	response.Success(c, gin.H{"started": started, "updating": started || service.AllService.GeoIPService.IsUpdating()})
}

func (co *Config) GeoIPLookup(c *gin.Context) {
	result, err := service.AllService.GeoIPService.Lookup(c.Query("ip"), c.GetHeader("Accept-Language"))
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	response.Success(c, result)
}

func (co *Config) UploadBrandAsset(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	opened, err := file.Open()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	defer opened.Close()
	mediaURL, err := service.StoreImage(opened, "branding")
	if err != nil {
		response.Fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	response.Success(c, gin.H{"url": mediaURL})
}

type aboutRelay struct {
	Name     string     `json:"name,omitempty"`
	LastSeen *time.Time `json:"last_seen,omitempty"`
	ID       string     `json:"id"`
	Version  string     `json:"version"`
	Native   string     `json:"native_state"`
	WSS      string     `json:"wss_state"`
}

type aboutInstance struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Available       bool         `json:"available"`
	StarryVersion   string       `json:"starry_version"`
	UpstreamVersion string       `json:"upstream_version"`
	ProtocolVersion string       `json:"protocol_version"`
	Relays          []aboutRelay `json:"relays"`
	Error           string       `json:"error,omitempty"`
}

func defaultAnnouncement() string {
	if hello := global.Config.Admin.Hello; hello != "" {
		return hello
	}
	if path := global.Config.Admin.HelloFile; path != "" {
		if b, err := os.ReadFile(path); err == nil {
			return string(b)
		}
	}
	return ""
}

func (co *Config) About(c *gin.Context) {
	result := gin.H{
		"kessoku":           gin.H{"version": service.AllService.AppService.GetAppVersion(), "github": "https://github.com/q1ngyang/rustdesk-api-kessoku"},
		"starry":            gin.H{"github": "https://github.com/q1ngyang/rustdesk-server-starry"},
		"client_connection": service.RustDeskClientConfigurationFor(&global.Config),
		"instances":         []aboutInstance{},
	}
	// Only the explicitly selected public override belongs in manual setup.
	// The portable configuration always uses automatic relay selection.
	if relay := service.RuntimeConfig(&global.Config).Rustdesk.RelayServer; relay != "" && relay != global.Config.Rustdesk.RelayServer {
		result["manual_relay"] = relay
	}
	if c.Query("connection_only") == "1" {
		response.Success(c, result)
		return
	}
	adminDetails := service.AllService.UserService.IsSuperAdmin(service.AllService.UserService.CurUser(c))
	instances := service.AllService.StarryControlService.Instances()
	details := make([]aboutInstance, 0, len(instances))
	ctx := controlContext(c)
	for _, instance := range instances {
		detail := aboutInstance{ID: instance.ID, Name: instance.Name, Available: instance.Available, Relays: []aboutRelay{}}
		if instance.Available {
			capabilities, err := service.AllService.StarryControlService.Capabilities(ctx, instance.ID)
			if err != nil {
				detail.Error = "capabilities_unavailable"
			} else {
				detail.StarryVersion = capabilities.Instance.StarryVersion
				detail.UpstreamVersion = capabilities.Instance.UpstreamVersion
				detail.ProtocolVersion = capabilities.Protocol.Version
			}
			relays, err := service.AllService.StarryControlService.RelayReport(ctx, instance.ID, "")
			if err != nil {
				if detail.Error == "" {
					detail.Error = "relay_inventory_unavailable"
				}
			} else {
				for _, relay := range relays.Relays {
					version := relay.Version
					if version == "" {
						version = "not_reported"
					}
					item := aboutRelay{ID: publicRelayHost(relay.ID), Version: version, Native: relay.Native.State, WSS: relay.WebSocket.State}
					if adminDetails {
						item.Name = relays.Managed[relay.ID].Name
						item.LastSeen = relays.Managed[relay.ID].LastSeen
					}
					detail.Relays = append(detail.Relays, item)
				}
			}
		}
		details = append(details, detail)
	}
	result["instances"] = details
	response.Success(c, result)
}

func publicRelayHost(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Hostname() != "" {
		return parsed.Hostname()
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		return strings.Trim(host, "[]")
	}
	if strings.HasPrefix(value, "[") && strings.Contains(value, "]") {
		return strings.Trim(strings.SplitN(value, "]", 2)[0], "[]")
	}
	if strings.Count(value, ":") == 1 {
		if host, port, ok := strings.Cut(value, ":"); ok && host != "" && port != "" {
			return host
		}
	}
	return value
}
