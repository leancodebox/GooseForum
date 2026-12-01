package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/captchaOpt"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/bundles/logincrypto"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/emailactivationservice"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/service/loginlogservice"
	"github.com/leancodebox/GooseForum/app/service/mfaservice"
	"github.com/leancodebox/GooseForum/app/service/registrationservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"

	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/validate"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/invitations"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"gorm.io/gorm"
)

func Logout(c *gin.Context) {
	raw, _ := authsessionservice.AccessToken(c)
	if raw != "" {
		if err := authsessionservice.RevokeRaw(c, raw); err != nil {
			c.JSON(http.StatusInternalServerError, component.FailDataCode(component.MessageOperationFailed, nil))
			return
		}
	}
	if cookie, err := c.Cookie("access_token"); err == nil && cookie != raw {
		if err := authsessionservice.RevokeRaw(c, cookie); err != nil {
			c.JSON(http.StatusInternalServerError, component.FailDataCode(component.MessageOperationFailed, nil))
			return
		}
	}
	authsessionservice.ClearCookie(c)
	c.JSON(http.StatusOK, component.SuccessData(
		"👋",
	))
}

var verifyImageCaptcha = captchaOpt.VerifyCaptcha

func AltchaChallenge(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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
	challenge, err := registrationservice.NewAltchaChallenge(action, c.ClientIP(), settings.RegistrationCaptcha.Difficulty)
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
	c.JSON(http.StatusOK, challenge)
}

func validAuthCaptcha(c *gin.Context, cfg *pageConfig.RegistrationCaptcha, action, id, answer, token string) bool {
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
	return registrationservice.VerifyHostedCaptcha(c.Request.Context(), *cfg, token, siteURL, action)
}

// Register 注册
func Register(c *gin.Context) {
	var r vo.RegReq
	if err := c.ShouldBindJSON(&r); err != nil {
		c.JSON(200, component.FailDataCode(component.MessageRequestInvalidFormat, nil))
		return
	}
	if err := validate.Valid(r); err != nil {
		c.JSON(200, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}

	r.Username = strings.TrimSpace(r.Username)
	r.Email = strings.TrimSpace(strings.ToLower(r.Email))
	email, securityConfig, err := registrationservice.CheckPolicy(r.Email, false)
	if err != nil {
		c.JSON(200, component.FailDataError(registrationError(err)))
		return
	}
	r.Email = email
	if err := registrationservice.CheckVerificationMail(securityConfig.EnableEmailVerification); err != nil {
		c.JSON(200, component.FailDataError(registrationError(err)))
		return
	}

	if !component.ValidateUsername(r.Username) {
		c.JSON(200, component.FailDataCode(component.MessageAuthUsernameInvalid, nil))
		return
	}

	if err := component.ValidatePassword(r.Password, 6); err != nil {
		c.JSON(200, component.FailDataError(err))
		return
	}

	if !validAuthCaptcha(c, securityConfig.RegistrationCaptcha, "register", r.CaptchaId, r.CaptchaCode, r.CaptchaToken) {
		c.JSON(200, component.FailDataCode(component.MessageAuthCaptchaInvalid, nil))
		return
	}
	if err := registrationservice.ConsumeSignup(r.Email, c.ClientIP(), securityConfig); err != nil {
		c.JSON(200, component.FailDataError(registrationError(err)))
		return
	}

	if users.ExistUsername(r.Username) {
		c.JSON(200, component.FailDataCode(component.MessageAuthUsernameExists, nil))
		return
	}

	if users.ExistEmail(r.Email) {
		c.JSON(200, component.FailDataCode(component.MessageAuthEmailExists, nil))
		return
	}

	invitationCode := strings.TrimSpace(r.InvitationCode)
	if securityConfig.InviteOnly && invitationCode == "" {
		c.JSON(200, component.FailDataError(registrationError(invitations.ErrRequired)))
		return
	}
	reservation := ""
	reservationCommitted := false
	if invitationCode != "" {
		if _, reservation, err = invitations.Reserve(invitationCode, time.Now(), 5*time.Minute); err != nil {
			c.JSON(200, component.FailDataError(registrationError(err)))
			return
		}
		defer func() {
			if !reservationCommitted {
				_ = invitations.Release(invitationCode, reservation, time.Now())
			}
		}()
	}

	var userEntity *users.EntityComplete
	if invitationCode == "" {
		userEntity, err = userservice.CreateUser(r.Username, r.Password, r.Email, securityConfig.EnableEmailVerification, r.Locale)
	} else {
		avatar := userservice.NewUserAvatar()
		err = dbconnect.Connect().Transaction(func(tx *gorm.DB) error {
			userEntity, err = userservice.CreateUserEntityWithDB(tx, r.Username, r.Password, r.Email, avatar, securityConfig.EnableEmailVerification, r.Locale)
			if err != nil {
				return err
			}
			if _, err := invitations.CommitWithDB(tx, invitationCode, reservation, userEntity.Id, time.Now()); err != nil {
				return err
			}
			return nil
		})
		reservationCommitted = err == nil
		if err == nil {
			err = userservice.InitializeCreatedUser(userEntity)
		}
	}
	if userEntity == nil || err != nil {
		slog.Error("注册创建用户失败", "username", r.Username, "email", r.Email, "error", err)
		c.JSON(200, component.FailDataError(registrationError(err)))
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
		c.JSON(http.StatusOK, component.SuccessDataCode(
			"注册成功，请前往邮箱验证您的账号",
			component.MessageAuthRegisterEmailVerify,

			nil))
		return
	}

	if err := authsessionservice.Issue(c, userEntity.Id, userEntity.TokenVersion, authsessionservice.LoginDetails{Method: "password", Reauthenticated: true}); err != nil {
		c.JSON(200, component.FailDataCode(component.MessageAuthRegisterRetryLogin, nil))
		return
	}

	c.JSON(http.StatusOK, component.SuccessDataCode("登录成功", component.MessageAuthLoginSuccess, nil))
}

type LoginReq struct {
	Username          string `json:"username" validate:"required"` // 可以是用户名或邮箱
	EncryptedPassword string `json:"encryptedPassword" validate:"required"`
	CaptchaToken      string `json:"captchaToken"`
	CaptchaId         string `json:"captchaId"`
	CaptchaCode       string `json:"captchaCode"`
}

func LoginPublicKey(c *gin.Context) {
	c.JSON(http.StatusOK, component.SuccessData(map[string]any{
		"publicKey": logincrypto.PublicKeyPEM(),
		"serverTs":  time.Now().UnixMilli(),
		"algorithm": "RSA-OAEP-256",
	}))
}

// Login 处理登录请求
func Login(c *gin.Context) {
	completed := false
	reason := "invalid_request"
	identity := ""
	defer func() {
		if !completed {
			loginlogservice.Failure(c, "password", "", reason, identity)
		}
	}()
	if registrationservice.AllowPasswordLogin(c.ClientIP()) != nil {
		reason = "rate_limited"
		c.JSON(http.StatusTooManyRequests, component.FailDataCode(component.MessageLoginRateLimited, nil))
		return
	}
	var req LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, component.FailDataCode(component.MessageRequestInvalidFormat, nil))
		return
	}

	if err := validate.Valid(req); err != nil {
		c.JSON(200, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}

	username := strings.TrimSpace(req.Username)
	identity = username

	if username == "" {
		c.JSON(200, component.FailDataCode(component.MessageRequestInvalidParams, nil))
		return
	}

	password, err := logincrypto.DecryptPassword(req.EncryptedPassword)
	if err != nil {
		slog.Info("登录密码解密失败", "username", username, "error", err)
		c.JSON(200, component.FailDataCode(component.MessageAuthLoginInvalidRequest, nil))
		return
	}

	if len(password) < 6 {
		c.JSON(200, component.FailDataCode(component.MessageAuthPasswordInvalidFormat, nil))
		return
	}

	security, err := hotdataserve.LoadSecuritySettings()
	if err != nil {
		reason = "settings_unavailable"
		c.JSON(http.StatusServiceUnavailable, component.FailDataCode(component.MessageAuthLoginFailed, nil))
		return
	}
	if !validAuthCaptcha(c, security.RegistrationCaptcha, "login", req.CaptchaId, req.CaptchaCode, req.CaptchaToken) {
		reason = "captcha_rejected"
		c.JSON(200, component.FailDataCode(component.MessageAuthCaptchaInvalid, nil))
		return
	}

	userEntity, err := users.Verify(username, password)
	if err != nil {
		slog.Info("登录失败", "username", username, "error", err)
		reason = "credentials_rejected"
		c.JSON(200, component.FailDataCode(component.MessageAuthInvalidCredentials, nil))
		return
	}
	if userEntity.EffectiveRestriction(time.Now()) == users.RestrictionBanned {
		reason = "account_banned"
		c.JSON(http.StatusForbidden, component.FailDataCode("auth.account.banned", component.MessageParams{"reason": userEntity.RestrictionReason}))
		return
	}

	if userEntity.NeedsEmailVerification(security.EnableEmailVerification) {
		reason = "email_unverified"
		c.JSON(200, resendPendingLogin(c, *userEntity))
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
		c.JSON(200, component.FailDataCode(code, nil))
		return
	}
	if challenge {
		completed = true
		c.JSON(http.StatusOK, component.SuccessData(map[string]any{"mfaRequired": true}))
		return
	}
	completed = true
	c.JSON(http.StatusOK, component.SuccessDataCode("登录成功", component.MessageAuthLoginSuccess, nil))
}
