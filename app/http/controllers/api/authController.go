package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/captchaOpt"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/bundles/logincrypto"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/bundles/validate"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/invitations"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/emailactivationservice"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/service/loginlogservice"
	"github.com/leancodebox/GooseForum/app/service/mfaservice"
	"github.com/leancodebox/GooseForum/app/service/registrationservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

func Logout(c fiber.Ctx) {
	raw, _ := authsessionservice.AccessToken(c)
	if raw != "" {
		if err := authsessionservice.RevokeRaw(c, raw); err != nil {
			c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageOperationFailed, nil))
			return
		}
	}
	if cookie := webctx.CookieValue(c, "access_token"); cookie != "" && cookie != raw {
		if err := authsessionservice.RevokeRaw(c, cookie); err != nil {
			c.Status(http.StatusInternalServerError).JSON(component.FailDataCode(component.MessageOperationFailed, nil))
			return
		}
	}
	authsessionservice.ClearCookie(c)
	c.Status(http.StatusOK).JSON(component.SuccessData(
		"👋",
	))
}

var verifyImageCaptcha = captchaOpt.VerifyCaptcha

func AltchaChallenge(c fiber.Ctx) {
	c.Set("Cache-Control", "no-store")
	settings, err := hotdataserve.LoadSecuritySettings()
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if settings.RegistrationCaptcha == nil || settings.RegistrationCaptcha.Provider != "altcha" {
		c.Status(http.StatusNotFound)
		return
	}
	action := c.Query("action")
	challenge, err := registrationservice.NewAltchaChallenge(action, c.IP(), settings.RegistrationCaptcha.Difficulty)
	if errors.Is(err, registrationservice.ErrInvalidAltchaAction) {
		c.Status(http.StatusBadRequest)
		return
	}
	if errors.Is(err, registrationservice.ErrRateLimited) {
		c.Status(http.StatusTooManyRequests)
		return
	}
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	c.Status(http.StatusOK).JSON(challenge)
}

func validAuthCaptcha(c fiber.Ctx, cfg *pageConfig.RegistrationCaptcha, action, id, answer, token string) bool {
	if cfg == nil || cfg.Provider == "image" || (action == "forgot" && cfg.Provider == "none") {
		return verifyImageCaptcha(id, answer)
	}
	if cfg.Provider == "altcha" {
		return registrationservice.VerifyAltcha(token, action)
	}
	if cfg.Provider == "none" {
		return true
	}
	siteURL := hotdataserve.GetSiteSettingsConfigCache().SiteUrl
	if siteURL == "" {
		siteURL = setting.URL("")
	}
	return registrationservice.VerifyHostedCaptcha(c.Context(), *cfg, token, siteURL, action)
}

// Register 注册
func Register(c fiber.Ctx) {
	var r vo.RegReq
	if err := c.Bind().JSON(&r); err != nil {
		c.Status(200).JSON(component.FailDataCode(component.MessageRequestInvalidFormat, nil))
		return
	}
	if err := validate.Valid(r); err != nil {
		c.Status(200).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}

	r.Username = strings.TrimSpace(r.Username)
	r.Email = strings.TrimSpace(strings.ToLower(r.Email))
	email, securityConfig, err := registrationservice.CheckPolicy(r.Email, false)
	if err != nil {
		c.Status(200).JSON(component.FailDataError(registrationError(err)))
		return
	}
	r.Email = email
	if err := registrationservice.CheckVerificationMail(securityConfig.EnableEmailVerification); err != nil {
		c.Status(200).JSON(component.FailDataError(registrationError(err)))
		return
	}

	if !component.ValidateUsername(r.Username) {
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthUsernameInvalid, nil))
		return
	}

	if err := component.ValidatePassword(r.Password, 6); err != nil {
		c.Status(200).JSON(component.FailDataError(err))
		return
	}

	if !validAuthCaptcha(c, securityConfig.RegistrationCaptcha, "register", r.CaptchaId, r.CaptchaCode, r.CaptchaToken) {
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthCaptchaInvalid, nil))
		return
	}
	if err := registrationservice.ConsumeSignup(r.Email, c.IP(), securityConfig); err != nil {
		c.Status(200).JSON(component.FailDataError(registrationError(err)))
		return
	}

	if users.ExistUsername(r.Username) {
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthUsernameExists, nil))
		return
	}

	if users.ExistEmail(r.Email) {
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthEmailExists, nil))
		return
	}

	invitationCode := strings.TrimSpace(r.InvitationCode)
	if securityConfig.InviteOnly && invitationCode == "" {
		c.Status(200).JSON(component.FailDataError(registrationError(invitations.ErrRequired)))
		return
	}
	var userEntity *users.EntityComplete
	if invitationCode == "" {
		userEntity, err = userservice.CreateUser(r.Username, r.Password, r.Email, securityConfig.EnableEmailVerification, r.Locale)
	} else {
		userEntity, err = userservice.CreateInvitedUser(r.Username, r.Password, r.Email, securityConfig.EnableEmailVerification, r.Locale, invitationCode)
	}
	if userEntity == nil || err != nil {
		slog.Error("注册创建用户失败", "username", r.Username, "email", r.Email, "error", err)
		c.Status(200).JSON(component.FailDataError(registrationError(err)))
		return
	}

	slog.Debug("注册用户创建成功", "userId", userEntity.Id, "username", userEntity.Username, "email", userEntity.Email, "enableEmailVerification", securityConfig.EnableEmailVerification)
	if securityConfig.EnableEmailVerification {
		if err = emailactivationservice.SendActivationEmail(userEntity); err != nil {
			slog.Error("添加邮件任务到队列失败", "userId", userEntity.Id, "email", userEntity.Email, "error", err)
		} else {
			slog.Debug("注册激活邮件任务已提交", "userId", userEntity.Id, "email", userEntity.Email, "enableEmailVerification", securityConfig.EnableEmailVerification)
		}
	}

	eventbus.Publish(context.Background(), &eventhandlers.UserSignUpEvent{
		UserId:   userEntity.Id,
		Username: userEntity.Username,
	})

	if userEntity.Id == 1 {
		WriteTopic(component.BetterRequest[WriteTopicReq]{
			Params: WriteTopicReq{
				Content:     userservice.GetWelcomeTopicContent(),
				Title:       "Hi With GooseForum",
				CategoryId:  []uint64{1},
				TopicStatus: 1,
			},
			UserId: userEntity.Id,
		})
	}

	if securityConfig.EnableEmailVerification {
		c.Status(http.StatusOK).JSON(component.SuccessDataCode(
			"注册成功，请前往邮箱验证您的账号",
			component.MessageAuthRegisterEmailVerify,

			nil))
		return
	}

	if err := authsessionservice.Issue(c, userEntity.Id, userEntity.TokenVersion, authsessionservice.LoginDetails{Method: "password", Reauthenticated: true}); err != nil {
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthRegisterRetryLogin, nil))
		return
	}

	c.Status(http.StatusOK).JSON(component.SuccessDataCode("登录成功", component.MessageAuthLoginSuccess, nil))
}

type LoginReq struct {
	Username          string `json:"username" validate:"required"` // 可以是用户名或邮箱
	EncryptedPassword string `json:"encryptedPassword" validate:"required"`
	CaptchaToken      string `json:"captchaToken"`
	CaptchaId         string `json:"captchaId"`
	CaptchaCode       string `json:"captchaCode"`
}

func LoginPublicKey(c fiber.Ctx) {
	c.Status(http.StatusOK).JSON(component.SuccessData(map[string]any{
		"publicKey": logincrypto.PublicKeyPEM(),
		"serverTs":  time.Now().UnixMilli(),
		"algorithm": "RSA-OAEP-256",
	}))
}

// Login 处理登录请求
func Login(c fiber.Ctx) {
	completed := false
	reason := "invalid_request"
	identity := ""
	defer func() {
		if !completed {
			loginlogservice.Failure(c, "password", "", reason, identity)
		}
	}()
	if registrationservice.AllowPasswordLogin(c.IP()) != nil {
		reason = "rate_limited"
		c.Status(http.StatusTooManyRequests).JSON(component.FailDataCode(component.MessageLoginRateLimited, nil))
		return
	}
	var req LoginReq
	if err := c.Bind().JSON(&req); err != nil {
		c.Status(200).JSON(component.FailDataCode(component.MessageRequestInvalidFormat, nil))
		return
	}

	if err := validate.Valid(req); err != nil {
		c.Status(200).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}

	username := strings.TrimSpace(req.Username)
	identity = username

	if username == "" {
		c.Status(200).JSON(component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}

	password, err := logincrypto.DecryptPassword(req.EncryptedPassword)
	if err != nil {
		slog.Info("登录密码解密失败", "username", username, "error", err)
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthLoginInvalidRequest, nil))
		return
	}

	if len(password) < 6 {
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthPasswordInvalidFormat, nil))
		return
	}

	security, err := hotdataserve.LoadSecuritySettings()
	if err != nil {
		reason = "settings_unavailable"
		c.Status(http.StatusServiceUnavailable).JSON(component.FailDataCode(component.MessageAuthLoginFailed, nil))
		return
	}
	if !validAuthCaptcha(c, security.RegistrationCaptcha, "login", req.CaptchaId, req.CaptchaCode, req.CaptchaToken) {
		reason = "captcha_rejected"
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthCaptchaInvalid, nil))
		return
	}

	userEntity, err := users.Verify(username, password)
	if err != nil {
		slog.Info("登录失败", "username", username, "error", err)
		reason = "credentials_rejected"
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthInvalidCredentials, nil))
		return
	}
	if userEntity.EffectiveRestriction(time.Now()) == users.RestrictionBanned {
		reason = "account_banned"
		c.Status(http.StatusForbidden).JSON(component.FailDataCode("auth.account.banned", component.MessageParams{"reason": userEntity.RestrictionReason}))
		return
	}

	if userEntity.NeedsEmailVerification(security.EnableEmailVerification) {
		reason = "email_unverified"
		c.Status(200).JSON(resendPendingLogin(c, *userEntity))
		return
	}

	challenge, err := mfaservice.CompleteFirstFactor(c, userEntity.Id, userEntity.TokenVersion, authsessionservice.LoginDetails{Method: "password", Reauthenticated: true}, "/")
	if err != nil {
		slog.Error("生成 token 失败", "userId", userEntity.Id, "error", err)
		reason = "session_rejected"
		code := component.MessageAuthLoginFailed
		if errors.Is(err, mfaservice.ErrUnavailable) || errors.Is(err, mfaservice.ErrVerification) {
			code = mfaErrorCode(err)
		}
		c.Status(200).JSON(component.FailDataCode(code, nil))
		return
	}
	if challenge {
		completed = true
		c.Status(http.StatusOK).JSON(component.SuccessData(map[string]any{"mfaRequired": true}))
		return
	}
	completed = true
	c.Status(http.StatusOK).JSON(component.SuccessDataCode("登录成功", component.MessageAuthLoginSuccess, nil))
}
