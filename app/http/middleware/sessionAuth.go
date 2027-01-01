package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
)

const SkipUpdateUserActivity = "SkipUpdateUserActivity"

func SessionAuthCheck(c fiber.Ctx) error {
	return withSession(c, true)
}

func SessionAuth(c fiber.Ctx) error {
	return withSession(c, false)
}

func withSession(c fiber.Ctx, required bool) error {
	id, err := resolveSession(c)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return nil
	}
	if id == 0 {
		if required {
			return c.Status(http.StatusUnauthorized).JSON(component.FailDataCode(component.MessageAuthRequired, nil))
		}
		return c.Next()
	}
	reviewTrust(c, id)
	err = c.Next()
	if !fiber.Locals[bool](c, SkipUpdateUserActivity) {
		eventbus.Publish(context.Background(), &eventhandlers.UserLastActiveUpdatedEvent{UserId: id, ActiveTime: time.Now()})
	}
	return err
}

// SessionAuthWithoutActivity keeps session and trust checks on event polls.
func SessionAuthWithoutActivity(c fiber.Ctx) error {
	id, err := resolveSession(c)
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return nil
	}
	if id != 0 {
		reviewTrust(c, id)
	}
	return c.Next()
}

// SessionAuthSilent resolves the account for inline images without activity events.
func SessionAuthSilent(c fiber.Ctx) error {
	if _, err := resolveSession(c); err != nil {
		c.Status(http.StatusServiceUnavailable)
		return nil
	}
	return c.Next()
}

func resolveSession(c fiber.Ctx) (uint64, error) {
	token, fromCookie := authsessionservice.AccessToken(c)
	if token == "" {
		return 0, nil
	}
	auth, err := authsessionservice.Authenticate(c, token, fromCookie)
	if errors.Is(err, authsessionservice.ErrUnavailable) {
		return 0, err
	}
	if err != nil {
		return 0, nil
	}
	c.Locals("userId", auth.Session.UserId)
	c.Locals("sessionId", auth.Session.Id)
	component.SetAuthenticatedAccount(c, auth.Account)
	c.Locals("authTime", auth.Session.AuthTime.Unix())
	// Old and federated sessions do not prove fresh credential verification.
	if auth.Session.Reauthenticated {
		c.Locals("authId", auth.Session.AuthId)
	}
	return auth.Session.UserId, nil
}

func NoUpdateUserActivity(c fiber.Ctx) error {
	c.Locals(SkipUpdateUserActivity, true)
	return c.Next()
}

func reviewTrust(c fiber.Ctx, id uint64) {
	path := c.Path()
	if strings.HasPrefix(path, "/p/post/") || strings.HasPrefix(path, "/file/") || strings.HasPrefix(path, "/api/forum/notifications") || strings.HasPrefix(path, "/api/forum/posts/window") || strings.HasPrefix(path, "/api/forum/chat/") {
		return
	}
	if fiber.Locals[bool](c, "trustReviewed") || strings.Contains(c.Path(), "/admin/") || c.Method() == "HEAD" || strings.Contains(c.Get("Purpose"), "prefetch") || strings.Contains(c.Get("Sec-Purpose"), "prefetch") {
		return
	}
	c.Locals("trustReviewed", true)
	account := component.AuthenticatedAccount(c, id)
	if account.Id != id {
		return
	}
	reviewed, err := trustlevelservice.ReviewAuthenticatedWithResult(account, time.Now())
	if reviewed {
		component.InvalidateRequestTrust(c)
	}
	if err != nil {
		slog.Warn("review trust failed", "userId", id, "error", err)
	}
}

func CheckLogin(c fiber.Ctx) error {
	userId := fiber.Locals[uint64](c, "userId")
	if userId == 0 {
		// 获取当前请求的完整URL作为重定向参数
		redirectURL := c.OriginalURL()
		return c.Redirect().Status(http.StatusFound).To("/login?redirect=" + redirectURL)
	}
	return c.Next()
}
