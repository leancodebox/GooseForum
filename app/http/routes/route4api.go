package routes

import (
	"log/slog"
	"net/http"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/http/controllers"
	"github.com/leancodebox/GooseForum/app/http/controllers/api"
	"github.com/leancodebox/GooseForum/app/http/controllers/forum"
	"github.com/leancodebox/GooseForum/app/http/middleware"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/resource"
)

func gzipEnabled() bool {
	return preferences.GetBool("server.gzip", true)
}

func assertRouter(ginApp *gin.Engine) {
	assetsFs, _ := resource.GetAssetsFS()
	staticFS, _ := resource.GetStaticFS()
	staticRoute := ginApp.Group("/")
	if gzipEnabled() {
		staticRoute.Use(middleware.CacheMiddleware)
		staticRoute.Use(gzip.Gzip(gzip.DefaultCompression))
		slog.Info("static assets gzip enabled", "cache", true)
	} else {
		slog.Info("static assets gzip disabled", "cache", false)
	}
	staticRoute.
		Use(middleware.BrowserCache).
		StaticFS("assets", http.FS(assetsFs)).
		StaticFS("static", http.FS(staticFS))
}

func viewRoute(ginApp *gin.Engine) {
	ginApp.GET("/outbound", controllers.Outbound)
	ginApp.GET("/reload", func(c *gin.Context) {
		if setting.IsProduction() {
			c.String(http.StatusNotFound, "404")
			return
		}
		if err := forum.ReloadTemplates(); err != nil {
			c.String(http.StatusInternalServerError, "模板刷新失败")
			return
		}
		c.String(200, "模板已刷新")
	})

	viewRouteApp := ginApp.Group("")
	viewRouteApp.Use(middleware.SessionAuth)
	if gzipEnabled() {
		viewRouteApp.Use(gzip.Gzip(gzip.DefaultCompression))
		slog.Info("view gzip enabled")
	} else {
		slog.Info("view gzip disabled")
	}

	viewRouteApp.GET("/", forum.Home)
	viewRouteApp.GET("/p/post/:id", forum.TopicDetail)
	viewRouteApp.GET("/p/post/:id/:postNo", forum.TopicDetail)
	viewRouteApp.GET("/u/:userId", forum.UserProfile)
	viewRouteApp.GET("/u/:userId/:section", forum.UserProfile)
	viewRouteApp.GET("/u/:userId/:section/:subsection", forum.UserProfile)
	viewRouteApp.GET("/c/:slug/:id", forum.Category)
	viewRouteApp.GET("/c/:slug/:id/l/:sort", forum.Category)
	viewRouteApp.GET("/categories", forum.Categories)
	viewRouteApp.GET("/members", forum.Members)
	viewRouteApp.GET("/links", forum.Links)
	viewRouteApp.GET("/terms", forum.Agreement)
	viewRouteApp.GET("/privacy", forum.Agreement)
	viewRouteApp.GET("/sponsors", forum.Sponsors)
	viewRouteApp.GET("/messages", middleware.CheckLogin, forum.Messages)
	viewRouteApp.GET("/drafts", middleware.CheckLogin, forum.Drafts)
	viewRouteApp.GET("/moderation", middleware.CheckLogin, forum.Moderation)
	viewRouteApp.GET("/settings", middleware.CheckLogin, forum.Settings)
	viewRouteApp.GET("/access-groups", middleware.CheckLogin, forum.AccessGroups)
	viewRouteApp.GET("/theme-preview", middleware.CheckLogin, middleware.CheckAnyPermissionOrNotFound, forum.ThemePreview)
	viewRouteApp.GET("/notifications", middleware.CheckLogin, forum.Notifications)
	viewRouteApp.GET("/publish", middleware.CheckLogin, forum.Publish)
	viewRouteApp.GET("/search", forum.Search)
	viewRouteApp.GET("/admin", middleware.CheckLogin, middleware.CheckAnyPermissionOrNotFound, forum.Manage)
	viewRouteApp.GET("/admin/*path", middleware.CheckLogin, middleware.CheckAnyPermissionOrNotFound, forum.Manage)
	viewRouteApp.GET("/login", forum.Login)
	viewRouteApp.GET("/oauth2/consent", middleware.CheckLogin, forum.OIDCConsent)
	viewRouteApp.GET("/reset-password", forum.ResetPassword)

	viewRouteApp.GET("/activate", controllers.ActivateAccount)

	ginApp.GET("/site-theme.css", forum.SiteThemeCSS)
}

func siteInfoRoute(ginApp *gin.Engine) {
	ginApp.GET("/manifest.webmanifest", forum.WebManifest)
	ginApp.GET("/favicon.ico", controllers.RenderFavicon)
	ginApp.GET("/indexnow-key.txt", controllers.RenderIndexNowKey)
	ginApp.GET("/robots.txt", controllers.RenderRobotsTxt)
	ginApp.GET("/sitemap.xml", controllers.RenderSitemapXml)
	ginApp.GET("/rss.xml", controllers.RenderRss)
}

func apiRoute(ginApp *gin.Engine, stopEventPolls <-chan struct{}) {
	baseApi := ginApp.Group("api")

	baseApi.GET("avatar-frames/svg/:code", api.FrameSVG)
	baseApi.POST("avatar-frames/display", UpButterReq(api.FrameDisplays))
	baseApi.POST("login", api.Login)
	baseApi.POST("mfa/login", api.MFALogin)
	baseApi.GET("login-public-key", api.LoginPublicKey)
	baseApi.POST("register", api.Register)
	baseApi.POST("logout", api.Logout)

	baseApi.GET("altcha-challenge", api.AltchaChallenge)
	baseApi.GET("get-captcha", UpQueryReq(api.GetCaptcha))
	baseApi.GET("user-card", UpQueryReq(api.GetUserCard))
	baseApi.POST("forgot-password", UpButterReq(api.ForgotPassword))
	baseApi.POST("reset-password", UpButterReq(api.ResetPassword))
	baseApi.GET("auth/:provider", middleware.SessionAuth, api.ProviderLogin)
	baseApi.POST("auth/:provider", middleware.SessionAuth, api.ProviderLogin)
	baseApi.GET("auth/:provider/callback", middleware.SessionAuth, api.ProviderCallback)

	loginApi := ginApp.Group("api").Use(middleware.SessionAuthCheck)
	loginApi.POST("interaction-visit", middleware.NoUpdateUserActivity, UpButterReq(api.InteractionVisit))
	loginApi.GET("interaction-mail", middleware.NoUpdateUserActivity, UpQueryReq(api.InteractionPreferences))
	loginApi.POST("interaction-mail", UpButterReq(api.SaveInteractionPreferences))
	ginApp.GET("/interaction-mail/stop/:id/:token", api.MailAction)
	ginApp.POST("/interaction-mail/stop/:id/:token", api.MailAction)
	loginApi.GET("trust-level", UpButterReq(api.MyTrustLevel))
	loginApi.POST("markdown-preview", middleware.NoUpdateUserActivity, UpJsonReq(api.PreviewPostMarkdown))
	loginApi.GET("mention-users", middleware.NoUpdateUserActivity, UpQueryReq(api.MentionUsers))
	loginApi.POST("set-user-privacy", middleware.CheckWritableAccount, UpButterReq(api.EditUserPrivacy))
	loginApi.POST("set-user-info", middleware.CheckWritableAccount, UpButterReq(api.EditUserInfo))
	loginApi.POST("set-user-profile-cover", middleware.CheckWritableAccount, UpButterReq(api.EditUserProfileCover))
	loginApi.POST("set-user-email", UpButterReq(api.EditUserEmail))
	loginApi.POST("resend-activation-email", UpButterReq(api.ResendActivationEmail))
	loginApi.POST("set-user-name", middleware.CheckWritableAccount, UpButterReq(api.EditUsername))
	loginApi.POST("set-preset-avatar", middleware.CheckWritableAccount, UpButterReq(api.SetPresetAvatar))
	loginApi.GET("avatar-frames", UpButterReq(api.MyFrames))
	loginApi.POST("avatar-frames/wear", middleware.CheckWritableAccount, UpButterReq(api.WearFrame))
	loginApi.POST("wear-badge", middleware.CheckWritableAccount, UpButterReq(api.WearBadge))
	loginApi.POST("upload-avatar", middleware.CheckWritableAccount, api.UploadAvatar)
	loginApi.POST("change-password", UpButterReq(api.ChangePassword))
	loginApi.GET("auth-sessions", UpButterReq(api.ListAuthSessions))
	loginApi.GET("mfa", UpButterReq(api.MFAStatus))
	loginApi.GET("auth-logs", middleware.NoUpdateUserActivity, UpQueryReq(api.ListAuthLogs))
	loginApi.POST("mfa/begin", UpJsonReq(api.MFABegin))
	loginApi.POST("mfa/change", UpJsonReq(api.MFAChange))
	loginApi.POST("auth-sessions/revoke", UpJsonReq(api.RevokeAuthSession))
	loginApi.POST("auth-sessions/revoke-others", UpButterReq(api.RevokeOtherAuthSessions))
	loginApi.POST("auth/:provider/unbind", UpJsonReq(api.UnbindOAuth))
	loginApi.GET("oauth/bindings", UpButterReq(api.GetOAuthBindings))
	loginApi.GET("oidc/grants", UpButterReq(api.ListMyOIDCGrants))
	loginApi.GET("agent-tokens", UpButterReq(api.ListAgentTokens))
	loginApi.POST("agent-tokens/create", middleware.AgentTokenManagement, middleware.CheckWritableAccount, UpJsonReq(api.CreateAgentToken))
	loginApi.POST("agent-tokens/revoke", middleware.AgentTokenManagement, UpJsonReq(api.RevokeAgentToken))
	loginApi.POST("agent-tokens/delete", middleware.AgentTokenManagement, UpJsonReq(api.DeleteAgentToken))
	loginApi.POST("agent-tokens/revoke-all", middleware.AgentTokenManagement, UpJsonReq(api.RevokeAllAgentTokens))
	loginApi.POST("oidc/grants/revoke", UpJsonReq(api.RevokeMyOIDCGrant))

	forumApi := baseApi.Group("forum")
	forumApi.GET("status", middleware.SessionAuth, middleware.NoUpdateUserActivity, UpButterReq(api.GetSiteStatus))
	limitEvents := middleware.LimitSiteEventRequests(hotdataserve.MaxConcurrentEventPolls)
	forumApi.GET("events", limitEvents, middleware.SessionAuthWithoutActivity, api.SiteEventsController{Stopping: stopEventPolls}.GetSiteEvents)
	forumApi.GET("get-site-statistics", middleware.SessionAuthCheck, middleware.CheckPermission(permission.Admin), ginUpNP(api.GetSiteStatistics))
	forumApi.GET("posts/window", middleware.SessionAuth, middleware.NoUpdateUserActivity, UpQueryReq(forum.PostWindow))
	forumApi.GET("posts/revisions", middleware.SessionAuth, middleware.NoUpdateUserActivity, UpQueryReq(api.ListPostRevisions))
	forumApi.GET("posts/revision", middleware.SessionAuth, middleware.NoUpdateUserActivity, UpQueryReq(api.GetPostRevision))

	forumLoginApi := forumApi.Use(middleware.SessionAuthCheck)
	forumLoginApi.GET("notifications", middleware.NoUpdateUserActivity, UpQueryReq(api.NotificationList))
	forumLoginApi.POST("notification/mark-read", middleware.CheckWritableAccount, UpButterReq(api.MarkAsRead))
	forumLoginApi.POST("notification/mark-all-read", middleware.CheckWritableAccount, UpButterReq(api.MarkAllAsRead))
	forumLoginApi.POST("topics/write", middleware.CheckWritableAccount, UpButterReq(api.WriteTopic))
	forumLoginApi.POST("topics/status", middleware.CheckWritableAccount, UpButterReq(api.UpdateTopicStatus))
	forumLoginApi.POST("posts/create", middleware.CheckWritableAccount, UpButterReq(api.CreatePost))
	forumLoginApi.POST("posts/update", middleware.CheckWritableAccount, UpButterReq(api.UpdatePost))
	forumLoginApi.POST("posts/delete", middleware.CheckWritableAccount, UpButterReq(api.DeletePost))
	forumLoginApi.POST("topics/like", middleware.CheckWritableAccount, UpButterReq(api.LikeTopic))
	forumLoginApi.POST("topics/bookmark", middleware.CheckWritableAccount, UpButterReq(api.BookmarkTopic))
	forumLoginApi.POST("topics/watch", middleware.CheckWritableAccount, UpButterReq(api.WatchTopic))
	forumLoginApi.GET("access-groups", middleware.NoUpdateUserActivity, UpButterReq(api.ListJoinableAccessGroups))
	forumLoginApi.POST("access-groups/apply", middleware.CheckWritableAccount, UpButterReq(api.ApplyToAccessGroup))
	forumLoginApi.GET("access-groups/managed", middleware.NoUpdateUserActivity, UpButterReq(api.ListManagedAccessGroups))
	forumLoginApi.POST("access-groups/managed/review", middleware.CheckWritableAccount, UpButterReq(api.ReviewManagedAccessGroupApplication))
	forumLoginApi.POST("follow-user", middleware.CheckWritableAccount, UpButterReq(api.FollowUser))
	forumLoginApi.POST("report", middleware.CheckWritableAccount, UpButterReq(forum.CreateReport))
	forumLoginApi.POST("topics/question", middleware.CheckWritableAccount, UpButterReq(forum.UpdateQuestion))
	forumLoginApi.POST("moderation/topic-discussion", middleware.CheckWritableAccount, UpButterReq(forum.UpdateTopicDiscussion))
	forumLoginApi.POST("moderation/topic-status", middleware.CheckWritableAccount, UpButterReq(forum.UpdateModerationTopicStatus))
	forumLoginApi.POST("moderation/post-status", middleware.CheckWritableAccount, UpButterReq(forum.UpdateModerationPostStatus))
	forumLoginApi.POST("moderation/reports", middleware.NoUpdateUserActivity, UpButterReq(forum.ModerationReportList))
	forumLoginApi.POST("moderation/report-status", middleware.CheckWritableAccount, UpButterReq(forum.UpdateModerationReportStatus))
	forumLoginApi.POST("moderation/logs", middleware.NoUpdateUserActivity, UpButterReq(forum.ModerationLogList))

	chatApi := forumApi.Group("chat")
	chatApi.POST("send", middleware.CheckWritableAccount, UpButterReq(api.SendMessage))
	chatApi.POST("messages", UpButterReq(api.GetMessages))
	chatApi.POST("mark-read", middleware.CheckWritableAccount, UpButterReq(api.MarkChatRead))

	adminApi := baseApi.Group("admin", middleware.SessionAuthCheck, middleware.CheckWritableAccount)
	api.RegisterStorage(adminApi.Group("storage", middleware.CheckPermission(permission.SiteManager)))
	adminApi.GET("cluster/nodes", middleware.NoUpdateUserActivity, middleware.CheckPermission(permission.Admin), UpButterReq(api.ClusterNodes))
	adminApi.Group("ai", middleware.CheckPermission(permission.Admin)).
		GET("settings", UpButterReq(api.GetAISettings)).
		POST("settings", UpFormReq(api.SaveAISettings)).
		POST("models", UpFormReq(api.ListAIModels)).
		POST("test", UpFormReq(api.TestAIModel))
	adminApi.Group("topic-summary", middleware.CheckPermission(permission.Admin)).
		GET("settings", UpButterReq(api.GetTopicSummarySettings)).
		POST("settings", UpFormReq(api.SaveTopicSummarySettings)).
		POST("preview", UpFormReq(api.PreviewTopicSummary))
	appearance := adminApi.Group("appearance", middleware.CheckPermission(permission.Admin))
	appearance.GET("", api.ThemeOverview)
	appearance.GET("profile", api.ThemeProfile)
	appearance.GET("plugins", api.ThemePlugins)
	appearance.POST("plugins", api.ThemePlugins)
	appearance.POST("plugins/install", api.ThemePlugins)
	appearance.POST("profile", api.SaveThemeProfile)
	appearance.POST("inspect", middleware.NoUpdateUserActivity, api.InspectTheme)
	appearance.POST("check", middleware.NoUpdateUserActivity, UpJsonReq(api.CheckTheme))
	appearance.POST("install", api.InstallTheme)
	appearance.POST("resync", middleware.NoUpdateUserActivity, UpButterReq(api.ResyncThemes))
	appearance.POST("activate", UpJsonReq(api.ChangeTheme))
	appearance.POST("remove", UpJsonReq(api.ChangeTheme))

	trustAdmin := adminApi.Group("", middleware.CheckPermission(permission.Admin))
	trustAdmin.GET("get-trust-settings", UpButterReq(api.GetTrustSettings))
	trustAdmin.POST("save-trust-settings", UpJsonReq(api.SaveTrustSettings))
	trustAdmin.GET("user-trust-level", UpQueryReq(api.UserTrustLevel))
	trustAdmin.POST("set-user-trust-level", UpJsonReq(api.SetUserTrustLevel))
	trustAdmin.GET("user-trust-level-history", UpQueryReq(api.UserTrustHistory))

	adminApi.POST("user-lookup", middleware.CheckPermission(permission.UserManager, permission.TopicsManager, permission.RoleManager), UpButterReq(api.AdminUserLookup))
	adminApi.POST("traffic-overview", middleware.CheckPermission(permission.Admin), UpButterReq(api.GetTrafficOverview))
	adminApi.POST("user-mfa-status", middleware.CheckPermission(permission.Admin), UpButterReq(api.AdminMFAStatus))
	adminApi.POST("user-mfa-reset", middleware.CheckPermission(permission.Admin), UpButterReq(api.AdminMFAReset))

	adminApi.
		Group("", middleware.CheckPermission(permission.UserManager)).
		GET("registration-invitations", UpButterReq(api.ListRegistrationInvitations)).
		POST("registration-invitations/create", UpButterReq(api.CreateRegistrationInvitation)).
		POST("registration-invitations/revoke", UpButterReq(api.RevokeRegistrationInvitation)).
		POST("registration-invitations/retry-email", UpButterReq(api.RetryRegistrationInvitationEmail)).
		GET("user-restriction-history", UpQueryReq(api.UserRestrictionHistory)).
		GET("auth-logs", UpQueryReq(api.AdminAuthLogs)).
		POST("user-list", UpButterReq(api.UserList)).
		POST("user-edit", UpButterReq(api.EditUser)).
		POST("user-badge-options", UpButterReq(api.UserBadgeOptions)).
		POST("save-user-badges", UpButterReq(api.SaveUserBadges)).
		GET("get-all-role-item", UpButterReq(api.GetAllRoleItem))

	adminApi.Group("", middleware.CheckPermission(permission.TopicsManager)).
		POST("topics/list", UpButterReq(api.TopicsList)).
		POST("topics/source", UpButterReq(api.TopicSource)).
		POST("topics/edit", UpButterReq(api.EditTopic)).
		POST("topics/review", UpButterReq(api.ReviewAdminTopic)).
		POST("topics/review-batch", UpButterReq(api.ReviewAdminTopicBatch)).
		POST("posts/review-list", UpButterReq(api.ReviewPostsList)).
		POST("posts/review", UpButterReq(api.ReviewAdminPost)).
		POST("posts/review-batch", UpButterReq(api.ReviewAdminPostBatch)).
		POST("topics/delete", UpButterReq(api.DeleteTopic)).
		POST("topics/pin-edit", UpButterReq(api.EditTopicPin)).
		POST("topics/categories-edit", UpButterReq(api.EditTopicCategories)).
		POST("category-list", UpButterReq(api.GetCategoryList)).
		POST("category-save", UpButterReq(api.SaveCategory)).
		POST("category-delete", UpButterReq(api.DeleteCategory)).
		POST("global-moderator-list", UpButterReq(api.GetGlobalModeratorList)).
		POST("global-moderator-add", UpButterReq(api.AddGlobalModerator)).
		POST("global-moderator-delete", UpButterReq(api.DeleteGlobalModerator)).
		POST("category-moderator-add", UpButterReq(api.AddCategoryModerator)).
		POST("category-moderator-delete", UpButterReq(api.DeleteCategoryModerator))

	adminApi.Group("", middleware.CheckPermission(permission.RoleManager)).
		POST("get-permission-list", UpButterReq(api.GetPermissionList)).
		POST("role-list", UpButterReq(api.RoleList)).
		POST("role-save", UpButterReq(api.RoleSave)).
		POST("role-delete", UpButterReq(api.RoleDel)).
		POST("access-control/overview", UpButterReq(api.GetAccessControlOverview)).
		POST("access-group/save", UpButterReq(api.SaveAccessGroup)).
		POST("access-group/delete", UpButterReq(api.DeleteAccessGroup)).
		POST("access-group/member-save", UpButterReq(api.SaveAccessGroupMember)).
		POST("access-group/member-delete", UpButterReq(api.DeleteAccessGroupMember)).
		POST("access-group/application-review", UpButterReq(api.ReviewAccessGroupApplication)).
		POST("category-access/save", UpButterReq(api.SaveCategoryAccess))

	adminApi.Group("", middleware.CheckPermission(permission.Admin)).
		POST("opt-record-page", UpButterReq(api.OptRecordPage))

	adminApi.Group("", middleware.CheckPermission(permission.PageManager)).
		GET("friend-links", UpButterReq(api.GetFriendLinks)).
		POST("save-friend-links", UpFormReq(api.SaveFriendLinks)).
		GET("sponsors", UpButterReq(api.GetSponsors)).
		POST("save-sponsors", UpFormReq(api.SaveSponsors)).
		GET("announcement", UpButterReq(api.GetAnnouncement)).
		POST("announcement-preview", UpJsonReq(api.PreviewAnnouncementMarkdown)).
		POST("save-announcement", UpFormReq(api.SaveAnnouncement))

	adminApi.Group("", middleware.CheckPermission(permission.SiteManager)).
		GET("server-version", UpButterReq(api.ServerVersion)).
		GET("site-settings", UpButterReq(api.GetSiteSettings)).
		POST("templates/list", UpJsonReq(api.ListTemplates)).
		POST("templates/preview", UpJsonReq(api.PreviewTemplate)).
		POST("templates/save", UpJsonReq(api.SaveTemplate)).
		POST("templates/test", UpJsonReq(api.TestTemplate)).
		GET("registration-agreements", UpButterReq(api.GetRegistrationAgreements)).
		POST("save-registration-agreement", UpJsonReq(api.SaveRegistrationAgreement)).
		POST("agreement-preview", UpJsonReq(api.PreviewAgreementMarkdown)).
		POST("save-site-settings", UpFormReq(api.SaveSiteSettings)).
		GET("oauth-settings", UpButterReq(api.GetOAuthSettings)).
		POST("save-oauth-settings", UpFormReq(api.SaveOAuthSettings)).
		GET("oidc-provider", UpButterReq(api.GetOIDCProviderStatus)).
		POST("oidc-provider", UpJsonReq(api.SaveOIDCProviderSettings)).
		POST("oidc-provider/rotate-signing-key", UpButterReq(api.RotateOIDCSigningKey)).
		POST("oidc-provider/reset-signing-key", UpButterReq(api.ResetOIDCSigningKey)).
		GET("oidc-clients", UpButterReq(api.ListOIDCClients)).
		POST("oidc-clients/create", UpJsonReq(api.CreateOIDCClient)).
		POST("oidc-clients/update", UpJsonReq(api.UpdateOIDCClient)).
		POST("oidc-clients/rotate-secret", UpJsonReq(api.RotateOIDCClientSecret)).
		POST("oidc-clients/delete", UpJsonReq(api.DeleteOIDCClient)).
		GET("oidc-clients/grants", UpButterReq(api.ListOIDCClientGrants)).
		POST("oidc-clients/revoke-grant", UpJsonReq(api.RevokeOIDCClientGrant)).
		GET("site-chrome", UpButterReq(api.GetSiteChrome)).
		POST("save-site-chrome", UpFormReq(api.SaveSiteChrome)).
		GET("site-theme", UpButterReq(api.GetSiteTheme)).
		POST("save-site-theme", UpFormReq(api.SaveSiteTheme)).
		POST("publish-site-theme", UpButterReq(api.PublishSiteTheme)).
		GET("mail-settings", UpButterReq(api.GetMailSettings)).
		POST("save-mail-settings", UpFormReq(api.SaveMailSettings)).
		POST("test-mail-connection", UpButterReq(api.TestMailConnection)).
		GET("ip-location", ginUpNP(api.IPLocationStatus)).
		POST("ip-location", api.SaveIPLocation).
		POST("ip-location/preview", api.PreviewIPLocation).
		POST("ip-location/test", UpJsonReq(api.TestIPLocationQuery)).
		GET("security-settings", UpButterReq(api.GetSecuritySettings)).
		POST("save-security-settings", UpJsonReq(api.SaveSecuritySettings)).
		GET("sensitive-word-settings", UpButterReq(api.GetSensitiveWordSettings)).
		POST("save-sensitive-word-settings", UpFormReq(api.SaveSensitiveWordSettings)).
		GET("sensitive-words", UpButterReq(api.SensitiveWordList)).
		POST("sensitive-word-save", UpButterReq(api.SaveSensitiveWord)).
		POST("sensitive-word-delete", UpButterReq(api.DeleteSensitiveWord)).
		GET("posting-settings", UpButterReq(api.GetPostingSettings)).
		GET("onebox-status", UpButterReq(api.GetOneboxStatus)).
		GET("agent-settings", UpButterReq(api.GetAgentSettings)).
		POST("save-agent-settings", UpJsonReq(api.SaveAgentSettings)).
		POST("save-posting-settings", UpFormReq(api.SavePostingSettings)).
		GET("seo-settings", UpButterReq(api.GetSEOSettings)).
		POST("save-seo-settings", UpFormReq(api.SaveSEOSettings)).
		POST("test-indexnow", UpFormReq(api.TestIndexNow)).
		GET("http-notify-settings", UpButterReq(api.GetHttpNotifySettings)).
		POST("save-http-notify-settings", UpFormReq(api.SaveHttpNotifySettings)).
		GET("frames", UpButterReq(api.FrameList)).
		POST("frame-save", func(c *gin.Context) {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		}, UpJsonReq(api.FrameSave)).
		POST("frame-recipients", middleware.CheckPermission(permission.UserManager), UpButterReq(api.FrameRecipients)).
		POST("frame-history", middleware.CheckPermission(permission.UserManager), UpButterReq(api.FrameHistory)).
		POST("frame-grant", middleware.CheckPermission(permission.UserManager), UpButterReq(api.FrameGrant)).
		GET("badges", UpButterReq(api.BadgeList)).
		POST("badge-save", UpButterReq(api.SaveBadge)).
		POST("badge-delete", UpButterReq(api.DeleteBadge)).
		POST("badge-recipients", middleware.CheckPermission(permission.UserManager), UpButterReq(api.BadgeRecipients)).
		POST("badge-recipient-update", middleware.CheckPermission(permission.UserManager), UpButterReq(api.UpdateBadgeRecipient)).
		POST("file-resources", UpButterReq(api.FileResourcePage)).
		POST("img-upload", api.SaveAdminImgByGinContext).
		POST("img-upload/init", api.InitDirectAdminImageUpload).
		POST("img-upload/complete", api.CompleteDirectAdminImageUpload).
		POST("img-upload/abort", api.AbortDirectImageUpload)

}

func fileServer(ginApp *gin.Engine) {
	r := ginApp.Group("file")
	r.POST("/attachments", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.UploadAttachment)
	r.GET("/attachments/policy", middleware.SessionAuthCheck, api.AttachmentPolicy)
	r.GET("/attachments/:id", middleware.SessionAuthSilent, api.DownloadAttachment)
	r.DELETE("/attachments/:id", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.CancelAttachment)
	r.POST("/img-upload", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.SaveImgByGinContext)
	r.POST("/img-upload/init", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.InitDirectImageUpload)
	r.POST("/img-upload/complete", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.CompleteDirectImageUpload)
	r.POST("/img-upload/abort", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.AbortDirectImageUpload)
	r.GET("/img/*filename", middleware.SessionAuthSilent, api.GetFileByFileName)
}
