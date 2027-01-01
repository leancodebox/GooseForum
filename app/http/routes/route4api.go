package routes

import (
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/http/controllers"
	"github.com/leancodebox/GooseForum/app/http/controllers/api"
	"github.com/leancodebox/GooseForum/app/http/controllers/forum"
	"github.com/leancodebox/GooseForum/app/http/middleware"
	"github.com/leancodebox/GooseForum/app/http/routegroup"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/resource"
)

func gzipEnabled() bool {
	return preferences.GetBool("server.gzip", true)
}

func assetRoutes(app *fiber.App) {
	assetsFs, _ := resource.GetAssetsFS()
	staticFS, _ := resource.GetStaticFS()
	gzip := gzipEnabled()
	slog.Info("static assets", "gzip", gzip)
	for prefix, files := range map[string]fs.FS{"/assets": assetsFs, "/static": staticFS} {
		handler := static.New("", static.Config{FS: files, ByteRange: true})
		methods := []string{fiber.MethodGet, fiber.MethodHead}
		if gzip {
			app.Add(methods, prefix+"/*", middleware.CacheMiddleware, middleware.Gzip, middleware.BrowserCache, handler)
		} else {
			app.Add(methods, prefix+"/*", middleware.BrowserCache, handler)
		}
	}
}

func viewRoute(app *fiber.App) {
	app.Get("/outbound", controllers.Outbound)
	app.Get("/reload", func(c fiber.Ctx) {
		if setting.IsProduction() {
			c.Status(http.StatusNotFound).SendString("404")
			return
		}
		if err := forum.ReloadTemplates(); err != nil {
			c.Status(http.StatusInternalServerError).SendString("模板刷新失败")
			return
		}
		c.Status(200).SendString("模板已刷新")
	})

	viewRouteApp := routegroup.New(app, "")
	viewRouteApp.Use(middleware.SessionAuth)
	if gzipEnabled() {
		viewRouteApp.Use(middleware.Gzip)
		slog.Info("view gzip enabled")
	} else {
		slog.Info("view gzip disabled")
	}

	viewRouteApp.Get("/", forum.Home)
	viewRouteApp.Get("/p/post/:id", forum.TopicDetail)
	viewRouteApp.Get("/p/post/:id/:postNo", forum.TopicDetail)
	viewRouteApp.Get("/u/:userId", forum.UserProfile)
	viewRouteApp.Get("/u/:userId/:section", forum.UserProfile)
	viewRouteApp.Get("/u/:userId/:section/:subsection", forum.UserProfile)
	viewRouteApp.Get("/c/:slug/:id", forum.Category)
	viewRouteApp.Get("/c/:slug/:id/l/:sort", forum.Category)
	viewRouteApp.Get("/categories", forum.Categories)
	viewRouteApp.Get("/members", forum.Members)
	viewRouteApp.Get("/links", forum.Links)
	viewRouteApp.Get("/terms", forum.Agreement)
	viewRouteApp.Get("/privacy", forum.Agreement)
	viewRouteApp.Get("/sponsors", forum.Sponsors)
	viewRouteApp.Get("/messages", middleware.CheckLogin, forum.Messages)
	viewRouteApp.Get("/drafts", middleware.CheckLogin, forum.Drafts)
	viewRouteApp.Get("/moderation", middleware.CheckLogin, forum.Moderation)
	viewRouteApp.Get("/settings", middleware.CheckLogin, forum.Settings)
	viewRouteApp.Get("/access-groups", middleware.CheckLogin, forum.AccessGroups)
	viewRouteApp.Get("/theme-preview", middleware.CheckLogin, middleware.CheckAnyPermissionOrNotFound, forum.ThemePreview)
	viewRouteApp.Get("/notifications", middleware.CheckLogin, forum.Notifications)
	viewRouteApp.Get("/publish", middleware.CheckLogin, forum.Publish)
	viewRouteApp.Get("/search", forum.Search)
	viewRouteApp.Get("/admin", middleware.CheckLogin, middleware.CheckAnyPermissionOrNotFound, forum.Manage)
	viewRouteApp.Get("/admin/*", middleware.CheckLogin, middleware.CheckAnyPermissionOrNotFound, forum.Manage)
	viewRouteApp.Get("/login", forum.Login)
	viewRouteApp.Get("/oauth2/consent", middleware.CheckLogin, forum.OIDCConsent)
	viewRouteApp.Get("/reset-password", forum.ResetPassword)

	viewRouteApp.Get("/activate", controllers.ActivateAccount)

	app.Get("/site-theme.css", forum.SiteThemeCSS)
}

func siteInfoRoute(app *fiber.App) {
	app.Get("/manifest.webmanifest", forum.WebManifest)
	app.Get("/favicon.ico", controllers.RenderFavicon)
	app.Get("/indexnow-key.txt", controllers.RenderIndexNowKey)
	app.Get("/robots.txt", controllers.RenderRobotsTxt)
	app.Get("/sitemap.xml", controllers.RenderSitemapXml)
	app.Get("/rss.xml", controllers.RenderRss)
}

func apiRoute(app *fiber.App, stopEventPolls <-chan struct{}) {
	baseApi := app.Group("/api")

	baseApi.Get("avatar-frames/svg/:code", api.FrameSVG)
	baseApi.Post("avatar-frames/display", endpoint(optionalBody, api.FrameDisplays))
	baseApi.Post("login", api.Login)
	baseApi.Post("mfa/login", api.MFALogin)
	baseApi.Get("login-public-key", api.LoginPublicKey)
	baseApi.Post("register", api.Register)
	baseApi.Post("logout", api.Logout)

	baseApi.Get("altcha-challenge", api.AltchaChallenge)
	baseApi.Get("get-captcha", endpoint(queryParams, api.GetCaptcha))
	baseApi.Get("user-card", endpoint(queryParams, api.GetUserCard))
	baseApi.Post("forgot-password", endpoint(optionalBody, api.ForgotPassword))
	baseApi.Post("reset-password", endpoint(optionalBody, api.ResetPassword))
	baseApi.Get("auth/:provider", middleware.SessionAuth, api.ProviderLogin)
	baseApi.Post("auth/:provider", middleware.SessionAuth, api.ProviderLogin)
	baseApi.Get("auth/:provider/callback", middleware.SessionAuth, api.ProviderCallback)

	loginApi := routegroup.New(app, "/api").Use(middleware.SessionAuthCheck)
	loginApi.Post("interaction-visit", middleware.NoUpdateUserActivity, endpoint(optionalBody, api.InteractionVisit))
	loginApi.Get("interaction-mail", middleware.NoUpdateUserActivity, endpoint(queryParams, api.InteractionPreferences))
	loginApi.Post("interaction-mail", endpoint(optionalBody, api.SaveInteractionPreferences))
	app.Get("/interaction-mail/stop/:id/:token", api.MailAction)
	app.Post("/interaction-mail/stop/:id/:token", api.MailAction)
	loginApi.Get("trust-level", endpoint(queryParams, api.MyTrustLevel))
	loginApi.Post("markdown-preview", middleware.NoUpdateUserActivity, endpoint(jsonBody, api.PreviewPostMarkdown))
	loginApi.Get("mention-users", middleware.NoUpdateUserActivity, endpoint(queryParams, api.MentionUsers))
	loginApi.Post("set-user-privacy", middleware.CheckWritableAccount, endpoint(optionalBody, api.EditUserPrivacy))
	loginApi.Post("set-user-info", middleware.CheckWritableAccount, endpoint(optionalBody, api.EditUserInfo))
	loginApi.Post("set-user-profile-cover", middleware.CheckWritableAccount, endpoint(optionalBody, api.EditUserProfileCover))
	loginApi.Post("set-user-email", endpoint(optionalBody, api.EditUserEmail))
	loginApi.Post("resend-activation-email", endpoint(optionalBody, api.ResendActivationEmail))
	loginApi.Post("set-user-name", middleware.CheckWritableAccount, endpoint(optionalBody, api.EditUsername))
	loginApi.Post("set-preset-avatar", middleware.CheckWritableAccount, endpoint(optionalBody, api.SetPresetAvatar))
	loginApi.Get("avatar-frames", endpoint(queryParams, api.MyFrames))
	loginApi.Post("avatar-frames/wear", middleware.CheckWritableAccount, endpoint(optionalBody, api.WearFrame))
	loginApi.Post("wear-badge", middleware.CheckWritableAccount, endpoint(optionalBody, api.WearBadge))
	loginApi.Post("upload-avatar", middleware.CheckWritableAccount, api.UploadAvatar)
	loginApi.Post("change-password", endpoint(optionalBody, api.ChangePassword))
	loginApi.Get("auth-sessions", endpoint(queryParams, api.ListAuthSessions))
	loginApi.Get("mfa", endpoint(queryParams, api.MFAStatus))
	loginApi.Get("auth-logs", middleware.NoUpdateUserActivity, endpoint(queryParams, api.ListAuthLogs))
	loginApi.Post("mfa/begin", endpoint(jsonBody, api.MFABegin))
	loginApi.Post("mfa/change", endpoint(jsonBody, api.MFAChange))
	loginApi.Post("auth-sessions/revoke", endpoint(jsonBody, api.RevokeAuthSession))
	loginApi.Post("auth-sessions/revoke-others", endpoint(optionalBody, api.RevokeOtherAuthSessions))
	loginApi.Post("auth/:provider/unbind", endpoint(jsonBody, api.UnbindOAuth))
	loginApi.Get("oauth/bindings", endpoint(queryParams, api.GetOAuthBindings))
	loginApi.Get("oidc/grants", endpoint(queryParams, api.ListMyOIDCGrants))
	loginApi.Get("agent-tokens", endpoint(queryParams, api.ListAgentTokens))
	loginApi.Post("agent-tokens/create", middleware.AgentTokenManagement, middleware.CheckWritableAccount, endpoint(jsonBody, api.CreateAgentToken))
	loginApi.Post("agent-tokens/revoke", middleware.AgentTokenManagement, endpoint(jsonBody, api.RevokeAgentToken))
	loginApi.Post("agent-tokens/delete", middleware.AgentTokenManagement, endpoint(jsonBody, api.DeleteAgentToken))
	loginApi.Post("agent-tokens/revoke-all", middleware.AgentTokenManagement, endpoint(jsonBody, api.RevokeAllAgentTokens))
	loginApi.Post("oidc/grants/revoke", endpoint(jsonBody, api.RevokeMyOIDCGrant))

	forumApi := baseApi.Group("forum")
	forumApi.Get("status", middleware.SessionAuth, middleware.NoUpdateUserActivity, endpoint(queryParams, api.GetSiteStatus))
	limitEvents := middleware.LimitSiteEventRequests(hotdataserve.MaxConcurrentEventPolls)
	forumApi.Get("events", limitEvents, middleware.SessionAuthWithoutActivity, api.SiteEventsController{Stopping: stopEventPolls}.GetSiteEvents)
	forumApi.Get("get-site-statistics", middleware.SessionAuthCheck, middleware.CheckPermission(permission.Admin), withoutParams(api.GetSiteStatistics))
	forumApi.Get("posts/window", middleware.SessionAuth, middleware.NoUpdateUserActivity, endpoint(queryParams, forum.PostWindow))
	forumApi.Get("posts/revisions", middleware.SessionAuth, middleware.NoUpdateUserActivity, endpoint(queryParams, api.ListPostRevisions))
	forumApi.Get("posts/revision", middleware.SessionAuth, middleware.NoUpdateUserActivity, endpoint(queryParams, api.GetPostRevision))

	forumLoginApi := routegroup.New(app, "/api/forum").Use(middleware.SessionAuthCheck)
	forumLoginApi.Get("notifications", middleware.NoUpdateUserActivity, endpoint(queryParams, api.NotificationList))
	forumLoginApi.Post("notification/mark-read", middleware.CheckWritableAccount, endpoint(optionalBody, api.MarkAsRead))
	forumLoginApi.Post("notification/mark-all-read", middleware.CheckWritableAccount, endpoint(optionalBody, api.MarkAllAsRead))
	forumLoginApi.Post("topics/write", middleware.CheckWritableAccount, endpoint(optionalBody, api.WriteTopic))
	forumLoginApi.Post("topics/status", middleware.CheckWritableAccount, endpoint(optionalBody, api.UpdateTopicStatus))
	forumLoginApi.Post("posts/create", middleware.CheckWritableAccount, endpoint(optionalBody, api.CreatePost))
	forumLoginApi.Post("posts/update", middleware.CheckWritableAccount, endpoint(optionalBody, api.UpdatePost))
	forumLoginApi.Post("posts/delete", middleware.CheckWritableAccount, endpoint(optionalBody, api.DeletePost))
	forumLoginApi.Post("topics/like", middleware.CheckWritableAccount, endpoint(optionalBody, api.LikeTopic))
	forumLoginApi.Post("topics/bookmark", middleware.CheckWritableAccount, endpoint(optionalBody, api.BookmarkTopic))
	forumLoginApi.Post("topics/watch", middleware.CheckWritableAccount, endpoint(optionalBody, api.WatchTopic))
	forumLoginApi.Get("access-groups", middleware.NoUpdateUserActivity, endpoint(queryParams, api.ListJoinableAccessGroups))
	forumLoginApi.Post("access-groups/apply", middleware.CheckWritableAccount, endpoint(optionalBody, api.ApplyToAccessGroup))
	forumLoginApi.Get("access-groups/managed", middleware.NoUpdateUserActivity, endpoint(queryParams, api.ListManagedAccessGroups))
	forumLoginApi.Post("access-groups/managed/review", middleware.CheckWritableAccount, endpoint(optionalBody, api.ReviewManagedAccessGroupApplication))
	forumLoginApi.Post("follow-user", middleware.CheckWritableAccount, endpoint(optionalBody, api.FollowUser))
	forumLoginApi.Post("report", middleware.CheckWritableAccount, endpoint(optionalBody, forum.CreateReport))
	forumLoginApi.Post("topics/question", middleware.CheckWritableAccount, endpoint(optionalBody, forum.UpdateQuestion))
	forumLoginApi.Post("moderation/topic-discussion", middleware.CheckWritableAccount, endpoint(optionalBody, forum.UpdateTopicDiscussion))
	forumLoginApi.Post("moderation/topic-status", middleware.CheckWritableAccount, endpoint(optionalBody, forum.UpdateModerationTopicStatus))
	forumLoginApi.Post("moderation/post-status", middleware.CheckWritableAccount, endpoint(optionalBody, forum.UpdateModerationPostStatus))
	forumLoginApi.Post("moderation/reports", middleware.NoUpdateUserActivity, endpoint(optionalBody, forum.ModerationReportList))
	forumLoginApi.Post("moderation/report-status", middleware.CheckWritableAccount, endpoint(optionalBody, forum.UpdateModerationReportStatus))
	forumLoginApi.Post("moderation/logs", middleware.NoUpdateUserActivity, endpoint(optionalBody, forum.ModerationLogList))

	chatApi := forumLoginApi.Group("chat")
	chatApi.Post("send", middleware.CheckWritableAccount, endpoint(optionalBody, api.SendMessage))
	chatApi.Post("messages", endpoint(optionalBody, api.GetMessages))
	chatApi.Post("mark-read", middleware.CheckWritableAccount, endpoint(optionalBody, api.MarkChatRead))

	adminApi := routegroup.New(app, "/api/admin").Use(middleware.SessionAuthCheck, middleware.CheckWritableAccount)
	api.RegisterStorage(adminApi.Group("storage", middleware.CheckPermission(permission.SiteManager)))
	adminApi.Get("cluster/nodes", middleware.NoUpdateUserActivity, middleware.CheckPermission(permission.Admin), endpoint(queryParams, api.ClusterNodes))
	adminApi.Group("ai", middleware.CheckPermission(permission.Admin)).
		Get("settings", endpoint(queryParams, api.GetAISettings)).
		Post("settings", endpoint(requiredBody, api.SaveAISettings)).
		Post("models", endpoint(requiredBody, api.ListAIModels)).
		Post("test", endpoint(requiredBody, api.TestAIModel))
	adminApi.Group("topic-summary", middleware.CheckPermission(permission.Admin)).
		Get("settings", endpoint(queryParams, api.GetTopicSummarySettings)).
		Post("settings", endpoint(requiredBody, api.SaveTopicSummarySettings)).
		Post("preview", endpoint(requiredBody, api.PreviewTopicSummary))
	appearance := adminApi.Group("appearance", middleware.CheckPermission(permission.Admin))
	appearance.Get("", api.ThemeOverview)
	appearance.Get("profile", api.ThemeProfile)
	appearance.Get("plugins", api.ThemePlugins)
	appearance.Post("plugins", api.ThemePlugins)
	appearance.Post("plugins/install", api.ThemePlugins)
	appearance.Post("profile", api.SaveThemeProfile)
	appearance.Post("inspect", middleware.NoUpdateUserActivity, api.InspectTheme)
	appearance.Post("check", middleware.NoUpdateUserActivity, endpoint(jsonBody, api.CheckTheme))
	appearance.Post("install", api.InstallTheme)
	appearance.Post("resync", middleware.NoUpdateUserActivity, endpoint(optionalBody, api.ResyncThemes))
	appearance.Post("activate", endpoint(jsonBody, api.ChangeTheme))
	appearance.Post("remove", endpoint(jsonBody, api.ChangeTheme))

	trustAdmin := adminApi.Group("", middleware.CheckPermission(permission.Admin))
	trustAdmin.Get("get-trust-settings", endpoint(queryParams, api.GetTrustSettings))
	trustAdmin.Post("save-trust-settings", endpoint(jsonBody, api.SaveTrustSettings))
	trustAdmin.Get("user-trust-level", endpoint(queryParams, api.UserTrustLevel))
	trustAdmin.Post("set-user-trust-level", endpoint(jsonBody, api.SetUserTrustLevel))
	trustAdmin.Get("user-trust-level-history", endpoint(queryParams, api.UserTrustHistory))

	adminApi.Post("user-lookup", middleware.CheckPermission(permission.UserManager, permission.TopicsManager, permission.RoleManager), endpoint(optionalBody, api.AdminUserLookup))
	adminApi.Post("traffic-overview", middleware.CheckPermission(permission.Admin), endpoint(optionalBody, api.GetTrafficOverview))
	adminApi.Post("user-mfa-status", middleware.CheckPermission(permission.Admin), endpoint(optionalBody, api.AdminMFAStatus))
	adminApi.Post("user-mfa-reset", middleware.CheckPermission(permission.Admin), endpoint(optionalBody, api.AdminMFAReset))

	adminApi.
		Group("", middleware.CheckPermission(permission.UserManager)).
		Get("registration-invitations", endpoint(queryParams, api.ListRegistrationInvitations)).
		Post("registration-invitations/create", endpoint(optionalBody, api.CreateRegistrationInvitation)).
		Post("registration-invitations/revoke", endpoint(optionalBody, api.RevokeRegistrationInvitation)).
		Post("registration-invitations/retry-email", endpoint(optionalBody, api.RetryRegistrationInvitationEmail)).
		Get("user-restriction-history", endpoint(queryParams, api.UserRestrictionHistory)).
		Get("auth-logs", endpoint(queryParams, api.AdminAuthLogs)).
		Post("user-list", endpoint(optionalBody, api.UserList)).
		Post("user-edit", endpoint(optionalBody, api.EditUser)).
		Post("user-badge-options", endpoint(optionalBody, api.UserBadgeOptions)).
		Post("save-user-badges", endpoint(optionalBody, api.SaveUserBadges)).
		Get("get-all-role-item", endpoint(queryParams, api.GetAllRoleItem))

	adminApi.Group("", middleware.CheckPermission(permission.TopicsManager)).
		Post("topics/list", endpoint(optionalBody, api.TopicsList)).
		Post("topics/source", endpoint(optionalBody, api.TopicSource)).
		Post("topics/edit", endpoint(optionalBody, api.EditTopic)).
		Post("topics/review", endpoint(optionalBody, api.ReviewAdminTopic)).
		Post("topics/review-batch", endpoint(optionalBody, api.ReviewAdminTopicBatch)).
		Post("posts/review-list", endpoint(optionalBody, api.ReviewPostsList)).
		Post("posts/review", endpoint(optionalBody, api.ReviewAdminPost)).
		Post("posts/review-batch", endpoint(optionalBody, api.ReviewAdminPostBatch)).
		Post("topics/delete", endpoint(optionalBody, api.DeleteTopic)).
		Post("topics/pin-edit", endpoint(optionalBody, api.EditTopicPin)).
		Post("topics/categories-edit", endpoint(optionalBody, api.EditTopicCategories)).
		Post("category-list", endpoint(optionalBody, api.GetCategoryList)).
		Post("category-save", endpoint(optionalBody, api.SaveCategory)).
		Post("category-delete", endpoint(optionalBody, api.DeleteCategory)).
		Post("global-moderator-list", endpoint(optionalBody, api.GetGlobalModeratorList)).
		Post("global-moderator-add", endpoint(optionalBody, api.AddGlobalModerator)).
		Post("global-moderator-delete", endpoint(optionalBody, api.DeleteGlobalModerator)).
		Post("category-moderator-add", endpoint(optionalBody, api.AddCategoryModerator)).
		Post("category-moderator-delete", endpoint(optionalBody, api.DeleteCategoryModerator))

	adminApi.Group("", middleware.CheckPermission(permission.RoleManager)).
		Post("get-permission-list", endpoint(optionalBody, api.GetPermissionList)).
		Post("role-list", endpoint(optionalBody, api.RoleList)).
		Post("role-save", endpoint(optionalBody, api.RoleSave)).
		Post("role-delete", endpoint(optionalBody, api.RoleDel)).
		Post("access-control/overview", endpoint(optionalBody, api.GetAccessControlOverview)).
		Post("access-group/save", endpoint(optionalBody, api.SaveAccessGroup)).
		Post("access-group/delete", endpoint(optionalBody, api.DeleteAccessGroup)).
		Post("access-group/member-save", endpoint(optionalBody, api.SaveAccessGroupMember)).
		Post("access-group/member-delete", endpoint(optionalBody, api.DeleteAccessGroupMember)).
		Post("access-group/application-review", endpoint(optionalBody, api.ReviewAccessGroupApplication)).
		Post("category-access/save", endpoint(optionalBody, api.SaveCategoryAccess))

	adminApi.Group("", middleware.CheckPermission(permission.Admin)).
		Post("opt-record-page", endpoint(optionalBody, api.OptRecordPage))

	adminApi.Group("", middleware.CheckPermission(permission.PageManager)).
		Get("friend-links", endpoint(queryParams, api.GetFriendLinks)).
		Post("save-friend-links", endpoint(requiredBody, api.SaveFriendLinks)).
		Get("sponsors", endpoint(queryParams, api.GetSponsors)).
		Post("save-sponsors", endpoint(requiredBody, api.SaveSponsors)).
		Get("announcement", endpoint(queryParams, api.GetAnnouncement)).
		Post("announcement-preview", endpoint(jsonBody, api.PreviewAnnouncementMarkdown)).
		Post("save-announcement", endpoint(requiredBody, api.SaveAnnouncement))

	adminApi.Group("", middleware.CheckPermission(permission.SiteManager)).
		Get("server-version", endpoint(queryParams, api.ServerVersion)).
		Get("site-settings", endpoint(queryParams, api.GetSiteSettings)).
		Post("templates/list", endpoint(jsonBody, api.ListTemplates)).
		Post("templates/preview", endpoint(jsonBody, api.PreviewTemplate)).
		Post("templates/save", endpoint(jsonBody, api.SaveTemplate)).
		Post("templates/test", endpoint(jsonBody, api.TestTemplate)).
		Get("registration-agreements", endpoint(queryParams, api.GetRegistrationAgreements)).
		Post("save-registration-agreement", endpoint(jsonBody, api.SaveRegistrationAgreement)).
		Post("agreement-preview", endpoint(jsonBody, api.PreviewAgreementMarkdown)).
		Post("save-site-settings", endpoint(requiredBody, api.SaveSiteSettings)).
		Get("oauth-settings", endpoint(queryParams, api.GetOAuthSettings)).
		Post("save-oauth-settings", endpoint(requiredBody, api.SaveOAuthSettings)).
		Get("oidc-provider", endpoint(queryParams, api.GetOIDCProviderStatus)).
		Post("oidc-provider", endpoint(jsonBody, api.SaveOIDCProviderSettings)).
		Post("oidc-provider/rotate-signing-key", endpoint(optionalBody, api.RotateOIDCSigningKey)).
		Post("oidc-provider/reset-signing-key", endpoint(optionalBody, api.ResetOIDCSigningKey)).
		Get("oidc-clients", endpoint(queryParams, api.ListOIDCClients)).
		Post("oidc-clients/create", endpoint(jsonBody, api.CreateOIDCClient)).
		Post("oidc-clients/update", endpoint(jsonBody, api.UpdateOIDCClient)).
		Post("oidc-clients/rotate-secret", endpoint(jsonBody, api.RotateOIDCClientSecret)).
		Post("oidc-clients/delete", endpoint(jsonBody, api.DeleteOIDCClient)).
		Get("oidc-clients/grants", endpoint(queryParams, api.ListOIDCClientGrants)).
		Post("oidc-clients/revoke-grant", endpoint(jsonBody, api.RevokeOIDCClientGrant)).
		Get("site-chrome", endpoint(queryParams, api.GetSiteChrome)).
		Post("save-site-chrome", endpoint(requiredBody, api.SaveSiteChrome)).
		Get("site-theme", endpoint(queryParams, api.GetSiteTheme)).
		Post("save-site-theme", endpoint(requiredBody, api.SaveSiteTheme)).
		Post("publish-site-theme", endpoint(optionalBody, api.PublishSiteTheme)).
		Get("mail-settings", endpoint(queryParams, api.GetMailSettings)).
		Post("save-mail-settings", endpoint(requiredBody, api.SaveMailSettings)).
		Post("test-mail-connection", endpoint(optionalBody, api.TestMailConnection)).
		Get("ip-location", withoutParams(api.IPLocationStatus)).
		Post("ip-location", api.SaveIPLocation).
		Post("ip-location/preview", api.PreviewIPLocation).
		Post("ip-location/test", endpoint(jsonBody, api.TestIPLocationQuery)).
		Get("security-settings", endpoint(queryParams, api.GetSecuritySettings)).
		Post("save-security-settings", endpoint(jsonBody, api.SaveSecuritySettings)).
		Get("sensitive-word-settings", endpoint(queryParams, api.GetSensitiveWordSettings)).
		Post("save-sensitive-word-settings", endpoint(requiredBody, api.SaveSensitiveWordSettings)).
		Get("sensitive-words", endpoint(queryParams, api.SensitiveWordList)).
		Post("sensitive-word-save", endpoint(optionalBody, api.SaveSensitiveWord)).
		Post("sensitive-word-delete", endpoint(optionalBody, api.DeleteSensitiveWord)).
		Get("posting-settings", endpoint(queryParams, api.GetPostingSettings)).
		Get("onebox-status", endpoint(queryParams, api.GetOneboxStatus)).
		Get("agent-settings", endpoint(queryParams, api.GetAgentSettings)).
		Post("save-agent-settings", endpoint(jsonBody, api.SaveAgentSettings)).
		Post("save-posting-settings", endpoint(requiredBody, api.SavePostingSettings)).
		Get("seo-settings", endpoint(queryParams, api.GetSEOSettings)).
		Post("save-seo-settings", endpoint(requiredBody, api.SaveSEOSettings)).
		Post("test-indexnow", endpoint(requiredBody, api.TestIndexNow)).
		Get("http-notify-settings", endpoint(queryParams, api.GetHttpNotifySettings)).
		Post("save-http-notify-settings", endpoint(requiredBody, api.SaveHttpNotifySettings)).
		Get("frames", endpoint(queryParams, api.FrameList)).
		Post("frame-save", middleware.LimitJSONBody(1<<20), endpoint(jsonBody, api.FrameSave)).
		Post("frame-recipients", middleware.CheckPermission(permission.UserManager), endpoint(optionalBody, api.FrameRecipients)).
		Post("frame-history", middleware.CheckPermission(permission.UserManager), endpoint(optionalBody, api.FrameHistory)).
		Post("frame-grant", middleware.CheckPermission(permission.UserManager), endpoint(optionalBody, api.FrameGrant)).
		Get("badges", endpoint(queryParams, api.BadgeList)).
		Post("badge-save", endpoint(optionalBody, api.SaveBadge)).
		Post("badge-delete", endpoint(optionalBody, api.DeleteBadge)).
		Post("badge-recipients", middleware.CheckPermission(permission.UserManager), endpoint(optionalBody, api.BadgeRecipients)).
		Post("badge-recipient-update", middleware.CheckPermission(permission.UserManager), endpoint(optionalBody, api.UpdateBadgeRecipient)).
		Post("file-resources", endpoint(optionalBody, api.FileResourcePage)).
		Post("img-upload", api.SaveAdminImg).
		Post("img-upload/init", api.InitDirectAdminImageUpload).
		Post("img-upload/complete", api.CompleteDirectAdminImageUpload).
		Post("img-upload/abort", api.AbortDirectImageUpload)

}

func fileServer(app *fiber.App) {
	r := app.Group("/file")
	r.Post("/attachments", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.UploadAttachment)
	r.Get("/attachments/policy", middleware.SessionAuthCheck, api.AttachmentPolicy)
	r.Get("/attachments/:id", middleware.SessionAuthSilent, api.DownloadAttachment)
	r.Delete("/attachments/:id", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.CancelAttachment)
	r.Post("/img-upload", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.SaveImg)
	r.Post("/img-upload/init", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.InitDirectImageUpload)
	r.Post("/img-upload/complete", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.CompleteDirectImageUpload)
	r.Post("/img-upload/abort", middleware.SessionAuthCheck, middleware.CheckWritableAccount, api.AbortDirectImageUpload)
	r.Get("/img/*", middleware.SessionAuthSilent, api.GetFileByFileName)
}
