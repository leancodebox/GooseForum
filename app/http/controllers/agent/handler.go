package agent

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	core "github.com/leancodebox/GooseForum/app/bundles/oidcprovider"
	"github.com/leancodebox/GooseForum/app/bundles/webctx"
	"github.com/leancodebox/GooseForum/app/models/forum/agenttokens"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/oidcproviderservice"
	"gorm.io/gorm"
)

type Handler struct {
	Provider func() (*core.Provider, error)
	Resolve  func(uint64) (accesscontrol.Snapshot, error)
	limits   limiter
}

type actor struct {
	User     users.EntityComplete
	ClientID string
	Source   string
	Scopes   []string
	Access   accesscontrol.Snapshot
	writable *bool
}

func New() *Handler {
	return &Handler{Provider: oidcproviderservice.DefaultProvider, Resolve: accesscontrol.Resolve}
}

func (h *Handler) Register(engine *fiber.App) {
	docs := engine.Group("/api/agent")
	docs.Get("/SKILL.md", h.skill)
	docs.Get("/v1/openapi.json", h.openapi)
	docs.Get("/v1/API.md", h.apiReference)
	docs.Get("/v1/site", h.site)
	g := docs.Group("/v1")
	g.Get("/me", h.authenticate, h.require(core.ScopeForumRead), h.me)
	g.Get("/categories", h.authenticate, h.categories)
	g.Get("/topics", h.authenticate, h.topics)
	g.Get("/search", h.authenticate, h.search)
	g.Get("/topics/:topicId", h.authenticate, h.topic)
	g.Get("/topics/:topicId/posts", h.authenticate, h.posts)
	g.Get("/posts/:postId", h.authenticate, h.post)
	g.Post("/topics", h.authenticate, h.require(core.ScopeTopicsCreate), h.createTopic)
	g.Patch("/topics/:topicId", h.authenticate, h.require(core.ScopeTopicsEdit), h.editTopic)
	g.Patch("/posts/:postId", h.authenticate, h.require(core.ScopePostsEdit), h.editPost)
	g.Post("/topics/:topicId/posts", h.authenticate, h.require(core.ScopePostsCreate), h.createPost)
	g.Post("/images", h.authenticate, h.require(core.ScopeImagesUpload), h.uploadImage)
	g.Get("/me/submissions", h.authenticate, h.require(core.ScopeForumRead), h.submissions)
	g.Get("/me/submissions/:submissionId", h.authenticate, h.require(core.ScopeForumRead), h.submission)
}

func requestID(c fiber.Ctx) string {
	if id := fiber.Locals[string](c, "agentRequestID"); id != "" {
		return id
	}
	id := uuid.NewString()
	c.Locals("agentRequestID", id)
	c.Set("X-Request-ID", id)
	return id
}

func fail(c fiber.Ctx, status int, code, message string) {
	c.Status(status).JSON(fiber.Map{"error": fiber.Map{"code": code, "message": message, "details": fiber.Map{}}, "requestId": requestID(c)})
}

func success(c fiber.Ctx, status int, data any) {
	c.Status(status).JSON(fiber.Map{"data": data, "requestId": requestID(c)})
}

func page(c fiber.Ctx, data any, pagination any) {
	c.Status(http.StatusOK).JSON(fiber.Map{"data": data, "pagination": pagination, "requestId": requestID(c)})
}

func current(c fiber.Ctx) *actor { return c.Locals("agentActor").(*actor) }

func enabled() bool { return hotdataserve.GetAgentSettingsConfigCache().Enabled }

func (h *Handler) authenticate(c fiber.Ctx) error {
	requestID(c)
	config := hotdataserve.GetAgentSettingsConfigCache()
	c.Set("Cache-Control", "private, no-store")
	if !config.Enabled {
		fail(c, 503, "agent_api_disabled", "Agent API is disabled")
		return nil
	}
	if !h.limits.allow("all-ip:"+c.IP(), config.IPPerMinute) {
		c.Set("Retry-After", "60")
		fail(c, 429, "rate_limited", "IP request limit reached")
		return nil
	}
	a := &actor{}
	header := c.Get("Authorization")
	if header != "" {
		parts := strings.Fields(header)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) > 512 {
			fail(c, 401, "invalid_token", "A valid Bearer credential is required")
			return nil
		}
		var userID, version uint64
		if strings.HasPrefix(parts[1], "gf_agent_") {
			if !config.ManualTokens {
				fail(c, 401, "invalid_token", "Manual tokens are disabled")
				return nil
			}
			token, err := agenttokens.GetByDigest(agenttokens.Digest(parts[1]))
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				fail(c, 503, "auth_unavailable", "Credential validation is unavailable")
				return nil
			}
			if err != nil || token.RevokedAt != nil || !time.Now().Before(token.ExpiresAt) || !agenttokens.ValidScopes(token.Scopes) {
				fail(c, 401, "invalid_token", "Credential is expired, revoked or invalid")
				return nil
			}
			userID, version = token.UserID, token.UserVersion
			a.Source, a.Scopes = agenttokens.Digest("manual:"+token.ID), token.Scopes
		} else {
			provider, err := h.Provider()
			if err != nil {
				fail(c, 503, "auth_unavailable", "Browser authorization is unavailable")
				return nil
			}
			token, err := provider.ValidateAccessToken(c.Context(), parts[1])
			if err != nil {
				if errors.Is(err, core.ErrServer) {
					fail(c, 503, "auth_unavailable", "Credential validation is unavailable")
				} else {
					fail(c, 401, "invalid_token", "Credential is expired, revoked or invalid")
				}
				return nil
			}
			if !slices.Contains(token.Scopes, core.ScopeForumRead) {
				fail(c, 403, "insufficient_scope", "forum:read is required")
				return nil
			}
			userID, err = strconv.ParseUint(token.UserID, 10, 64)
			if err != nil || userID == 0 {
				fail(c, 401, "invalid_token", "Invalid account")
				return nil
			}
			version = token.UserVersion
			a.ClientID, a.Scopes = token.ClientID, token.Scopes
			// Stable across token refresh, and unambiguous across user/client pairs.
			identity, _ := json.Marshal([]string{token.UserID, token.ClientID})
			a.Source = agenttokens.Digest("oauth:" + string(identity))
		}
		var err error
		a.User, err = users.Get(userID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			fail(c, 503, "auth_unavailable", "Account lookup is unavailable")
			return nil
		}
		if err != nil || a.User.TokenVersion != version || a.User.EffectiveRestriction(time.Now()) == users.RestrictionBanned {
			fail(c, 401, "invalid_token", "Account credentials changed or account is unavailable")
			return nil
		}
	}
	key, maximum := "ip:"+c.IP(), config.AnonymousReadPerMinute
	if a.User.Id != 0 {
		key, maximum = "source:"+a.Source, config.ReadPerMinute
	}
	if !h.limits.allow(key, maximum) {
		c.Set("Retry-After", "60")
		fail(c, 429, "rate_limited", "Request limit reached")
		return nil
	}
	if a.User.Id != 0 && !h.limits.allow("user:"+strconv.FormatUint(a.User.Id, 10), config.UserReadPerMinute) {
		c.Set("Retry-After", "60")
		fail(c, 429, "rate_limited", "Account request limit reached")
		return nil
	}
	if (c.Method() == http.MethodPost || c.Method() == http.MethodPatch) && a.User.Id != 0 && !h.limits.allow("write:"+strconv.FormatUint(a.User.Id, 10), config.WritePerMinute) {
		c.Set("Retry-After", "60")
		fail(c, 429, "rate_limited", "Write limit reached")
		return nil
	}
	var err error
	a.Access, err = h.Resolve(a.User.Id)
	if err != nil {
		fail(c, 503, "permissions_unavailable", "Permissions are unavailable")
		return nil
	}
	c.Locals("agentActor", a)
	started := time.Now()
	err = c.Next()
	slog.Info("agent request", "requestId", requestID(c), "credentialId", a.Source, "clientId", a.ClientID, "userId", a.User.Id, "operation", c.Route().Path, "status", c.Response().StatusCode(), "duration", time.Since(started))
	return err
}

func (h *Handler) require(scope string) fiber.Handler {
	return func(c fiber.Ctx) error {
		a := current(c)
		if a.User.Id == 0 {
			c.Set("WWW-Authenticate", `Bearer realm="GooseForum Agent API"`)
			fail(c, 401, "auth_required", "Browser authorization or a manual token is required")
			return nil
		}
		if !slices.Contains(a.Scopes, scope) {
			fail(c, 403, "insufficient_scope", "Required scope: "+scope)
			return nil
		}
		return c.Next()
	}
}

func decode(c fiber.Ctx, dest any) bool {
	if webctx.MediaType(c) != fiber.MIMEApplicationJSON {
		fail(c, 400, "invalid_request", "Content-Type must be application/json")
		return false
	}
	if err := webctx.StrictJSON(c, 1<<20, dest); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(c, 413, "request_too_large", "Request exceeds 1 MiB")
		} else {
			fail(c, 400, "invalid_request", "Invalid JSON or unknown fields")
		}
		return false
	}
	return true
}

func id(value string) (uint64, bool) {
	v, err := strconv.ParseUint(value, 10, 64)
	return v, err == nil && v > 0 && strconv.FormatUint(v, 10) == value
}

func limit(c fiber.Ctx) (int, bool) {
	if c.Query("limit") == "" {
		return 20, true
	}
	n, err := strconv.Atoi(c.Query("limit"))
	if err != nil || n < 1 || n > 50 {
		fail(c, 400, "invalid_request", "limit must be between 1 and 50")
		return 0, false
	}
	return n, true
}

type bucket struct {
	start time.Time
	count int
}
type limiter struct {
	mu      sync.Mutex
	entries map[string]bucket
	cleaned time.Time
}

func (l *limiter) allow(key string, max int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if max < 1 {
		max = 1
	}
	now := time.Now()
	if l.entries == nil {
		l.entries = map[string]bucket{}
	}
	if now.Sub(l.cleaned) >= time.Minute {
		for key, b := range l.entries {
			if now.Sub(b.start) >= time.Minute {
				delete(l.entries, key)
			}
		}
		l.cleaned = now
	}
	b, exists := l.entries[key]
	if !exists && len(l.entries) >= 10000 {
		return false
	}
	if now.Sub(b.start) >= time.Minute {
		b = bucket{start: now}
	}
	if b.count >= max {
		return false
	}
	b.count++
	l.entries[key] = b
	return true
}
