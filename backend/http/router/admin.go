package router

import (
	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/controller/admin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/controller/admin/my"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/middleware"
	_ "github.com/q1ngyang/rustdesk-api-kessoku/v3/docs/admin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func Init(g *gin.Engine) {

	//swagger
	//g.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	if global.Config.App.ShowSwagger == 1 {
		g.GET("/admin/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.InstanceName("admin")))
	}

	adg := g.Group("/api/admin")
	adg.Use(middleware.RequestBodyLimit(2 << 20))
	LoginBind(adg)
	g.POST("/api/fleet/v1/report", admin.FleetReport)
	g.POST("/api/fleet/v2/report", admin.FleetReport)
	adg.GET("/user/register/captcha", admin.RegistrationCaptcha)
	adg.POST("/user/register", (&admin.User{}).Register)

	ConfigBind(adg)

	adg.Use(middleware.BackendUserAuth())
	AuthenticatedLoginBind(adg)
	//FileBind(adg)
	UserBind(adg)
	AdminScopeBind(adg)
	GroupBind(adg)
	TagBind(adg)
	AddressBookBind(adg)
	PeerBind(adg)
	PresenceBind(adg)
	OauthBind(adg)
	LoginLogBind(adg)
	AuditBind(adg)
	AddressBookCollectionBind(adg)
	AddressBookCollectionRuleBind(adg)
	UserTokenBind(adg)

	//deprecated by ConfigBind
	//rs := &admin.Rustdesk{}
	//adg.GET("/server-config", rs.ServerConfig)
	//adg.GET("/app-config", rs.AppConfig)
	//deprecated end

	MyBind(adg)

	ServerControlBind(adg)
	RustdeskCmdBind(adg)
	DeviceGroupBind(adg)
	//访问静态文件
	//g.StaticFS("/upload", http.Dir(global.Config.Gin.ResourcesPath+"/upload"))
}

func PresenceBind(rg *gin.RouterGroup) {
	group := rg.Group("/presence/v2").Use(middleware.SuperAdminPrivilege())
	group.GET("/metrics", (&admin.Presence{}).Metrics)
}

func ServerControlBind(adg *gin.RouterGroup) {
	controller := &admin.StarryControl{}
	group := adg.Group("/server-control/v1", middleware.SuperAdminPrivilege())
	fleet := group.Group("/instances/:id/fleet")
	fleet.GET("", admin.Fleet)
	fleet.POST("/nodes", admin.Fleet)
	fleet.POST("/nodes/:node/action", admin.Fleet)
	fleet.GET("/nodes/:node/stats", admin.Fleet)
	fleet.GET("/nodes/:node/logs", admin.Fleet)
	fleet.POST("/geo", admin.Fleet)
	fleet.GET("/geo/v2/:op", admin.FleetRouting)
	fleet.POST("/geo/v2/:op", admin.FleetRouting)
	fleet.POST("/rollout", admin.Fleet)
	group.GET("/instances", controller.Instances)
	group.GET("/instances/:id/capabilities", controller.Capabilities)
	group.GET("/instances/:id/status", controller.Status)
	group.GET("/instances/:id/relays", controller.Relays)
	group.POST("/instances/:id/allocation-simulations", controller.SimulateAllocation)
	group.GET("/instances/:id/config", controller.GetConfig)
	group.GET("/instances/:id/config/schema", controller.GetConfigSchema)
	group.POST("/instances/:id/config/validate", controller.ValidateConfig)
	group.POST("/instances/:id/config/plan", controller.PlanConfig)
	group.POST("/instances/:id/config/apply", controller.ApplyConfig)
	group.GET("/instances/:id/operations/:operation_id", controller.Operation)
	group.GET("/instances/:id/config/history", controller.ConfigHistory)
	group.POST("/instances/:id/config/rollback", controller.RollbackConfig)
	group.POST("/instances/:id/runtime/reload", controller.ReloadRuntime)
	group.GET("/instances/:id/logs/sources", controller.LogSources)
	group.GET("/instances/:id/logs", controller.Logs)
	group.POST("/instances/:id/logs/level", controller.SetLogLevel)
	group.GET("/audit-events", controller.AuditEvents)
}

func RustdeskCmdBind(adg *gin.RouterGroup) {
	if !global.Config.ServerControl.LegacyCommandEnabled {
		return
	}
	cont := &admin.Rustdesk{}
	rg := adg.Group("/rustdesk").Use(middleware.SuperAdminPrivilege())
	rg.POST("/sendCmd", cont.SendCmd)
	rg.GET("/cmdList", cont.CmdList)
	rg.POST("/cmdDelete", cont.CmdDelete)
	rg.POST("/cmdCreate", cont.CmdCreate)
}
func LoginBind(rg *gin.RouterGroup) {
	cont := &admin.Login{}
	rg.POST("/login", cont.Login)
	rg.GET("/captcha", cont.Captcha)
	rg.GET("/login-options", cont.LoginOptions)
	rg.POST("/oidc/auth", cont.OidcAuth)
	rg.GET("/oidc/auth-query", cont.OidcAuthQuery)
}

// AuthenticatedLoginBind must be called only after BackendUserAuth has been
// attached to the admin group. Logout needs both the authenticated user and
// the presented token in the Gin context so it can revoke the session.
func AuthenticatedLoginBind(rg *gin.RouterGroup) {
	rg.POST("/logout", (&admin.Login{}).Logout)
}

func UserBind(rg *gin.RouterGroup) {
	aR := rg.Group("/user")
	{
		cont := &admin.User{}
		aR.GET("/current", cont.Current)
		aR.POST("/profile", cont.UpdateCurrentProfile)
		aR.POST("/preferences", cont.UpdatePreferences)
		aR.POST("/changeCurPwd", cont.ChangeCurPwd)
		aR.POST("/myOauth", cont.MyOauth)
		//aR.GET("/myPeer", cont.MyPeer)
		aR.POST("/groupUsers", cont.GroupUsers)
		aR.GET("/two-factor", cont.TwoFactorStatus)
		aR.POST("/two-factor/begin", cont.BeginTwoFactor)
		aR.POST("/two-factor/confirm", cont.ConfirmTwoFactor)
		aR.POST("/two-factor/disable", cont.DisableTwoFactor)
		aR.POST("/avatar", cont.UploadAvatar)
	}
	aRP := rg.Group("/user").Use(middleware.AdminPrivilege())
	{
		cont := &admin.User{}
		aRP.GET("/list", cont.List)
		aRP.GET("/detail/:id", cont.Detail)
		aRP.POST("/create", cont.Create)
		aRP.POST("/update", cont.Update)
		aRP.POST("/changePwd", cont.UpdatePassword)
		aRP.POST("/revokeSessions", cont.RevokeSessions)
	}
	rg.Group("/user").Use(middleware.SuperAdminPrivilege()).POST("/delete", (&admin.User{}).Delete)
}

func AdminScopeBind(rg *gin.RouterGroup) {
	aR := rg.Group("/admin_scope").Use(middleware.SuperAdminPrivilege())
	cont := &admin.AdminScope{}
	aR.GET("/detail/:id", cont.Detail)
	aR.GET("/options", cont.Options)
	aR.POST("/update", cont.Update)
}

func GroupBind(rg *gin.RouterGroup) {
	aR := rg.Group("/group").Use(middleware.AdminPrivilege())
	{
		cont := &admin.Group{}
		aR.GET("/list", cont.List)
		aR.GET("/detail/:id", cont.Detail)
		aR.POST("/update", cont.Update)
	}
	super := rg.Group("/group").Use(middleware.SuperAdminPrivilege())
	super.POST("/create", (&admin.Group{}).Create)
	super.POST("/delete", (&admin.Group{}).Delete)
}

func DeviceGroupBind(rg *gin.RouterGroup) {
	aR := rg.Group("/device_group").Use(middleware.SuperAdminPrivilege())
	{
		cont := &admin.DeviceGroup{}
		aR.GET("/list", cont.List)
		aR.GET("/detail/:id", cont.Detail)
		aR.POST("/create", cont.Create)
		aR.POST("/update", cont.Update)
		aR.POST("/delete", cont.Delete)
	}
}

func TagBind(rg *gin.RouterGroup) {
	aR := rg.Group("/tag").Use(middleware.AdminPrivilege())
	{
		cont := &admin.Tag{}
		aR.GET("/list", cont.List)
		aR.GET("/detail/:id", cont.Detail)
		aR.POST("/create", cont.Create)
		aR.POST("/update", cont.Update)
		aR.POST("/delete", cont.Delete)
	}
}

func AddressBookBind(rg *gin.RouterGroup) {
	aR := rg.Group("/address_book")
	{
		cont := &admin.AddressBook{}
		arp := aR.Use(middleware.AdminPrivilege())
		arp.GET("/list", cont.List)
		//arp.GET("/detail/:id", cont.Detail)
		arp.POST("/create", cont.Create)
		arp.POST("/update", cont.Update)
		arp.POST("/delete", cont.Delete)
		arp.POST("/batchCreate", cont.BatchCreate)
		arp.POST("/batchCreateFromPeers", cont.BatchCreateFromPeers)

	}
}
func PeerBind(rg *gin.RouterGroup) {
	aR := rg.Group("/peer")
	aR.POST("/simpleData", (&admin.Peer{}).SimpleData)
	aR.Use(middleware.AdminPrivilege())
	{
		cont := &admin.Peer{}
		aR.POST("/access", cont.Access)
		aR.GET("/access-state/:row", cont.AccessState)
		aR.GET("/list", cont.List)
		aR.GET("/detail/:id", cont.Detail)
		aR.POST("/update", cont.Update)
		aR.POST("/delete", cont.Delete)
		aR.POST("/batchDelete", cont.BatchDelete)
	}
	rg.Group("/peer").Use(middleware.SuperAdminPrivilege()).POST("/create", (&admin.Peer{}).Create)
}

func OauthBind(rg *gin.RouterGroup) {
	aR := rg.Group("/oauth")
	{
		cont := &admin.Oauth{}
		aR.POST("/confirm", cont.Confirm)
		aR.POST("/bind", cont.ToBind)
		aR.POST("/bindConfirm", cont.BindConfirm)
		aR.POST("/unbind", cont.Unbind)
		aR.GET("/info", cont.Info)
	}
	arp := aR.Use(middleware.SuperAdminPrivilege())
	{
		cont := &admin.Oauth{}
		arp.GET("/list", cont.List)
		arp.GET("/detail/:id", cont.Detail)
		arp.POST("/create", cont.Create)
		arp.POST("/update", cont.Update)
		arp.POST("/delete", cont.Delete)

	}

}
func LoginLogBind(rg *gin.RouterGroup) {
	cont := &admin.LoginLog{}
	aR := rg.Group("/login_log").Use(middleware.SuperAdminPrivilege())
	aR.GET("/list", cont.List)
	aR.POST("/delete", cont.Delete)
	aR.POST("/batchDelete", cont.BatchDelete)
}
func AuditBind(rg *gin.RouterGroup) {
	cont := &admin.Audit{}
	aR := rg.Group("/audit_conn").Use(middleware.SuperAdminPrivilege())
	aR.GET("/list", cont.ConnList)
	aR.POST("/delete", cont.ConnDelete)
	aR.POST("/batchDelete", cont.BatchConnDelete)
	afR := rg.Group("/audit_file").Use(middleware.SuperAdminPrivilege())
	afR.GET("/list", cont.FileList)
	afR.POST("/delete", cont.FileDelete)
	afR.POST("/batchDelete", cont.BatchFileDelete)
}
func AddressBookCollectionBind(rg *gin.RouterGroup) {
	aR := rg.Group("/address_book_collection").Use(middleware.AdminPrivilege())
	{
		cont := &admin.AddressBookCollection{}
		aR.GET("/list", cont.List)
		aR.GET("/detail/:id", cont.Detail)
		aR.POST("/update", cont.Update)
	}
	super := rg.Group("/address_book_collection").Use(middleware.SuperAdminPrivilege())
	super.POST("/create", (&admin.AddressBookCollection{}).Create)
	super.POST("/delete", (&admin.AddressBookCollection{}).Delete)

}
func AddressBookCollectionRuleBind(rg *gin.RouterGroup) {
	aR := rg.Group("/address_book_collection_rule").Use(middleware.AdminPrivilege())
	{
		cont := &admin.AddressBookCollectionRule{}
		aR.GET("/list", cont.List)
		aR.GET("/detail/:id", cont.Detail)
		aR.POST("/create", cont.Create)
		aR.POST("/update", cont.Update)
		aR.POST("/delete", cont.Delete)
	}
}
func UserTokenBind(rg *gin.RouterGroup) {
	aR := rg.Group("/user_token").Use(middleware.SuperAdminPrivilege())
	cont := &admin.UserToken{}
	aR.GET("/list", cont.List)
	aR.POST("/delete", cont.Delete)
	aR.POST("/batchDelete", cont.BatchDelete)
}
func ConfigBind(rg *gin.RouterGroup) {
	aR := rg.Group("/config")
	rs := &admin.Config{}

	aR.GET("/admin", rs.AdminConfig)

	aR.Use(middleware.BackendUserAuth())
	aR.GET("/app", rs.AppConfig)
	aR.GET("/about", rs.About)
	aR.GET("/geoip/lookup", rs.GeoIPLookup)
	super := aR.Group("/branding").Use(middleware.SuperAdminPrivilege())
	super.GET("", rs.Branding)
	super.POST("", rs.UpdateBranding)
	super.POST("/upload", rs.UploadBrandAsset)
	system := aR.Group("/system-settings").Use(middleware.SuperAdminPrivilege())
	system.GET("", rs.SystemSettings)
	system.GET("/services", rs.LinkedServices)
	system.POST("/services", rs.ChangeServices)
	system.POST("", rs.UpdateSystemSettings)
	system.POST("/geoip/update", rs.UpdateGeoIPDatabase)

}

/*
func FileBind(rg *gin.RouterGroup) {
	aR := rg.Group("/file")
	{
		cont := &admin.File{}
		aR.POST("/notify", cont.Notify)
		aR.OPTIONS("/oss_token", nil)
		aR.OPTIONS("/upload", nil)
		aR.GET("/oss_token", cont.OssToken)
		aR.POST("/upload", cont.Upload)
	}
}*/

func MyBind(rg *gin.RouterGroup) {
	{
		cont := &my.AddressBook{}
		rg.GET("/my/address_book/list", cont.List)
		rg.POST("/my/address_book/create", cont.Create)
		rg.POST("/my/address_book/update", cont.Update)
		rg.POST("/my/address_book/delete", cont.Delete)
		rg.POST("/my/address_book/batchCreateFromPeers", cont.BatchCreateFromPeers)
		rg.POST("/my/address_book/batchUpdateTags", cont.BatchUpdateTags)
	}

	{
		cont := &my.Tag{}
		rg.GET("/my/tag/list", cont.List)
		rg.POST("/my/tag/create", cont.Create)
		rg.POST("/my/tag/update", cont.Update)
		rg.POST("/my/tag/delete", cont.Delete)
	}

	{
		cont := &my.AddressBookCollection{}
		rg.GET("/my/address_book_collection/list", cont.List)
		rg.POST("/my/address_book_collection/create", cont.Create)
		rg.POST("/my/address_book_collection/update", cont.Update)
		rg.POST("/my/address_book_collection/delete", cont.Delete)
	}

	{
		cont := &my.AddressBookCollectionRule{}
		rg.GET("/my/address_book_collection_rule/list", cont.List)
		rg.POST("/my/address_book_collection_rule/create", cont.Create)
		rg.POST("/my/address_book_collection_rule/update", cont.Update)
		rg.POST("/my/address_book_collection_rule/delete", cont.Delete)
	}
	{
		cont := &my.Peer{}
		rg.GET("/my/peer/list", cont.List)
		rg.GET("/my/connections", cont.History)
		rg.POST("/my/connections/sync", cont.RecentSync)

	}

	{
		cont := &my.LoginLog{}
		rg.GET("/my/login_log/list", cont.List)
		rg.POST("/my/login_log/delete", cont.Delete)
		rg.POST("/my/login_log/batchDelete", cont.BatchDelete)
	}
}
