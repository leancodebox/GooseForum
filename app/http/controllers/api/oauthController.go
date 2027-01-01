package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/redirectopt"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/forum"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/loginlogservice"
	"github.com/leancodebox/GooseForum/app/service/mfaservice"
	"github.com/leancodebox/GooseForum/app/service/oauthservice"
	"github.com/markbates/goth/gothic"
)

// ProviderLogin 开始OAuth登录/绑定流程（根据登录状态自动判断）
func ProviderLogin(c fiber.Ctx) {
	provider := c.Params("provider")
	if !oauthservice.IsProviderEnabled(provider) {
		slog.Warn("OAuth start provider unavailable", "provider", provider)
		oauthStartFailure(c, http.StatusNotFound, component.MessageOAuthCallbackFailed)
		return
	}
	signup := false
	if c.Method() == fiber.MethodPost && c.Query("mode") == "login" {
		// Only a submitted field can confirm signup. FormValue also searches the query.
		var form struct {
			Accepted []string `form:"accepted"`
		}
		signup = c.Bind().Form(&form) == nil && len(form.Accepted) > 0 && form.Accepted[0] == "true"
	}
	if signup {
		localDev := setting.IsLocal() && c.Get("Origin") != "" && c.Get("Origin") == preferences.GetString("resource.reactDevServer")
		if !localDev && !redirectopt.SameOrigin(c) {
			oauthStartFailure(c, http.StatusForbidden, component.MessageRequestInvalidParams)
			return
		}
	}
	if c.Method() == http.MethodPost && c.Query("mode") != "bind" && !signup {
		oauthStartFailure(c, http.StatusBadRequest, component.MessageRequestInvalidParams)
		return
	}
	var authority oauthservice.BindingAuthority
	if c.Query("mode") == "bind" {
		var code component.MessageCode
		authority, code = authorizeOAuthBinding(c)
		if code != "" {
			oauthStartFailure(c, http.StatusForbidden, code)
			return
		}
	}
	request, err := gothRequest(c)
	if err != nil {
		oauthStartFailure(c, http.StatusBadRequest, component.MessageRequestInvalidParams)
		return
	}
	w := &oauthWriter{Ctx: c, headers: make(http.Header)}
	defer w.flush()
	mode := c.Query("mode")
	if mode != "bind" {
		mode = "login"
	}
	if signup {
		mode = "register"
	}
	if err := oauthservice.StartFlow(w, request, provider, component.LoginUserId(c), mode, c.Query("redirect"), authority); err != nil {
		slog.Error("OAuth start flow failed", "provider", provider, "error", err)
		oauthStartFailure(c, http.StatusBadRequest, component.MessageOAuthCallbackFailed)
		return
	}
	authURL, err := gothic.GetAuthURL(w, request)
	if err != nil {
		slog.Error("OAuth start failed", "provider", provider, "error", err)
		oauthStartFailure(c, http.StatusInternalServerError, component.MessageOAuthCallbackFailed)
		return
	}
	if signup {
		c.Redirect().Status(http.StatusSeeOther).To(authURL)
		return
	}
	if c.Method() == http.MethodPost {
		c.Status(http.StatusOK).JSON(component.SuccessData(map[string]any{"redirect": authURL}))
		return
	}
	c.Redirect().Status(http.StatusTemporaryRedirect).To(authURL)
}

func oauthStartFailure(c fiber.Ctx, status int, code component.MessageCode) {
	if c.Method() == http.MethodPost {
		c.Status(status).JSON(component.FailDataCode(code, nil))
		return
	}
	forum.RenderOAuthErrorPage(c, status, code)
}

func authorizeOAuthBinding(c fiber.Ctx) (oauthservice.BindingAuthority, component.MessageCode) {
	userID, sessionID := component.LoginUserId(c), fiber.Locals[uint64](c, "sessionId")
	if userID == 0 || sessionID == 0 {
		return oauthservice.BindingAuthority{}, component.MessageAuthRequired
	}
	user, err := users.Get(userID)
	if err != nil || user.EffectiveRestriction(time.Now()) == users.RestrictionBanned {
		return oauthservice.BindingAuthority{}, component.MessageAuthRequired
	}
	if user.NeedsEmailVerification(hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification) {
		return oauthservice.BindingAuthority{}, component.MessageAuthEmailUnverified
	}
	var req UnbindOAuthReq
	if c.Method() == http.MethodPost {
		if err := c.Bind().JSON(&req); err != nil || len(req.MFACode) > 128 {
			return oauthservice.BindingAuthority{}, component.MessageRequestInvalidParams
		}
	}
	// GET carries no code: an MFA account must start binding through POST.
	if err := mfaservice.VerifySecondFactor(c, userID, req.MFACode); err != nil {
		return oauthservice.BindingAuthority{}, mfaErrorCode(err)
	}
	return oauthservice.BindingAuthority{SessionID: sessionID, TokenVersion: user.TokenVersion}, ""
}

// ProviderCallback 处理OAuth登录/绑定回调（根据登录状态自动判断）
func ProviderCallback(c fiber.Ctx) {
	provider := c.Params("provider")
	completed := false
	defer func() {
		if !completed {
			loginlogservice.Failure(c, "oauth", provider, "callback_rejected")
		}
	}()
	if !oauthservice.IsProviderEnabled(provider) {
		forum.RenderOAuthErrorPage(c, http.StatusNotFound, component.MessageOAuthCallbackFailed)
		return
	}
	w := &oauthWriter{Ctx: c, headers: make(http.Header)}
	defer w.flush()
	request, err := gothRequest(c)
	if err != nil {
		forum.RenderOAuthErrorPage(c, 400, component.MessageOAuthCallbackFailed)
		return
	}

	// 完成 OAuth 流程
	gothUser, err := gothic.CompleteUserAuth(w, request)
	if err != nil {
		slog.Error("OAuth callback failed", "provider", provider, "error", err)
		forum.RenderInternalOAuthErrorPage(c, component.MessageOAuthCallbackFailed)
		return
	}
	if gothUser.Provider != provider {
		slog.Warn("OAuth provider mismatch", "routeProvider", provider, "userProvider", gothUser.Provider)
		forum.RenderOAuthErrorPage(c, http.StatusBadRequest, component.MessageOAuthCallbackFailed)
		return
	}
	flow, err := oauthservice.ConsumeFlow(w, request, provider)
	if err != nil {
		slog.Warn("OAuth flow validation failed", "provider", provider, "error", err)
		forum.RenderOAuthErrorPage(c, http.StatusBadRequest, component.MessageOAuthCallbackFailed)
		return
	}

	if flow.Mode == "bind" {
		currentUserId := component.LoginUserId(c)
		if currentUserId == 0 || currentUserId != flow.UserID {
			forum.RenderOAuthErrorPage(c, http.StatusUnauthorized, component.MessageAuthRequired)
			return
		}
		user, err := users.Get(currentUserId)
		if err != nil || user.EffectiveRestriction(time.Now()) == users.RestrictionBanned || user.NeedsEmailVerification(hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification) {
			forum.RenderOAuthErrorPage(c, http.StatusForbidden, component.MessagePermissionUserFrozen)
			return
		}
		if err := flow.ValidateBinding(currentUserId, fiber.Locals[uint64](c, "sessionId"), user.TokenVersion); err != nil {
			forum.RenderOAuthErrorPage(c, http.StatusUnauthorized, component.MessageAuthRequired)
			return
		}

		// 绑定模式：处理OAuth绑定
		err = oauthservice.ProcessOAuthBind(currentUserId, gothUser)
		if err != nil {
			c.Redirect().Status(http.StatusTemporaryRedirect).To("/settings?tab=binding")
			return
		}
		// 绑定成功，重定向到账户设置页面
		completed = true
		loginlogservice.Record(c, loginlogservice.Event{UserID: currentUserId, Action: "oauth_bind", Method: "oauth", Provider: provider, Result: "success"})
		c.Redirect().Status(http.StatusTemporaryRedirect).To("/settings?tab=binding")
	} else {
		// 登录模式：处理OAuth登录
		user, err := oauthservice.ProcessOAuthCallback(gothUser, flow.Mode == "register", c.IP())
		if errors.Is(err, oauthservice.ErrAgreementRequired) {
			completed = true
			c.Redirect().Status(http.StatusSeeOther).To("/login?mode=register&redirect=" + url.QueryEscape(flow.Redirect))
			return
		}
		if err != nil {
			slog.Error("Process OAuth callback failed", "error", err)
			mapped := registrationError(err).(component.MessageError)
			if mapped.Code == component.MessageAuthRegisterFailed {
				forum.RenderInternalOAuthErrorPage(c, component.MessageOAuthProcessFailed)
			} else {
				forum.RenderOAuthErrorPage(c, http.StatusForbidden, mapped.Code)
			}
			return
		}

		if user.EffectiveRestriction(time.Now()) == users.RestrictionBanned {
			forum.RenderOAuthErrorPage(c, http.StatusForbidden, component.MessagePermissionUserFrozen)
			return
		}
		if user.NeedsEmailVerification(hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification) {
			forum.RenderOAuthErrorPage(c, http.StatusForbidden, component.MessageAuthEmailUnverified)
			return
		}

		challenge, err := mfaservice.CompleteFirstFactor(c, user.Id, user.TokenVersion, authsessionservice.LoginDetails{Method: "oauth", Provider: provider}, flow.Redirect)
		if err != nil {
			slog.Error("Generate JWT token failed", "error", err)
			code := component.MessageOAuthTokenFailed
			if errors.Is(err, mfaservice.ErrUnavailable) || errors.Is(err, mfaservice.ErrVerification) {
				code = mfaErrorCode(err)
			}
			forum.RenderInternalOAuthErrorPage(c, code)
			return
		}
		if challenge {
			completed = true
			c.Redirect().Status(http.StatusFound).To("/login?mfa=1")
			return
		}
		completed = true
		redirect := flow.Redirect
		if redirect == "" {
			redirect = "/"
		}
		c.Redirect().Status(http.StatusFound).To(redirect)
	}
}

// UnbindOAuth 解绑OAuth账户
type UnbindOAuthReq struct {
	MFACode string `json:"mfaCode"`
}

func UnbindOAuth(req component.BetterRequest[UnbindOAuthReq]) component.Response {
	// 检查用户是否已登录
	userID := req.UserId

	provider := req.Ctx.Params("provider")
	if err := mfaservice.VerifySecondFactor(req.Ctx, userID, req.Params.MFACode); err != nil {
		return component.FailResponseCode(mfaErrorCode(err), nil)
	}

	// 解绑OAuth账户
	err := oauthservice.UnbindOAuth(userID, provider)
	if err != nil {
		return component.FailResponseCode(
			component.MessageOAuthUnbindFailed,

			component.MessageParams{"error": err.Error(), "provider": provider})

	}
	loginlogservice.Record(req.Ctx, loginlogservice.Event{UserID: userID, Action: "oauth_unbind", Method: "oauth", Provider: provider, Result: "success"})
	return component.SuccessResponseCode("解绑成功", component.MessageOAuthUnbindSuccess, component.MessageParams{"provider": provider})
}

// GetOAuthBindings 获取用户的OAuth绑定状态
func GetOAuthBindings(req component.BetterRequest[component.Null]) component.Response {
	return component.SuccessResponse(oauthservice.BindingProviders(req.UserId))
}

// Goth and Gorilla sessions require net/http. Keep the provider authoritative
// even when the callback includes a query parameter of the same name.
func gothRequest(c fiber.Ctx) (*http.Request, error) {
	request, err := adaptor.ConvertRequest(c, true)
	if err != nil {
		return nil, err
	}
	q := request.URL.Query()
	q.Set("provider", c.Params("provider"))
	request.URL.RawQuery = q.Encode()
	return request, nil
}

// Goth sessions use net/http to append Set-Cookie response headers.
type oauthWriter struct {
	fiber.Ctx
	headers http.Header
}

func (w *oauthWriter) Header() http.Header  { return w.headers }
func (w *oauthWriter) WriteHeader(code int) { w.Status(code) }
func (w *oauthWriter) flush() {
	for name, values := range w.headers {
		for _, v := range values {
			w.Response().Header.Add(name, v)
		}
	}
}
