package routes

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	core "github.com/leancodebox/GooseForum/app/bundles/oidcprovider"
	oidchttp "github.com/leancodebox/GooseForum/app/http/controllers/oidcprovider"
	"github.com/leancodebox/GooseForum/app/http/middleware"
	"github.com/leancodebox/GooseForum/app/service/oidcproviderservice"
)

// RegisterOIDCProvider registers protocol endpoints after the application has
// constructed its provider runtime. These responses intentionally bypass the
// GooseForum API envelope.
func RegisterOIDCProvider(engine *fiber.App, handler *oidchttp.Handler) {
	group := engine.Group("/oauth2")
	group.Get("/.well-known/openid-configuration", handler.Discovery)
	group.Get("/authorize", middleware.SessionAuth, handler.Authorize)
	group.Post("/authorize", middleware.SessionAuth, handler.Authorize)
	group.Get("/authorize/resume", middleware.SessionAuth, handler.ResumeAuthorization)
	group.Get("/consent/details", middleware.SessionAuth, handler.ConsentDetails)
	group.Post("/consent", middleware.SessionAuth, handler.ConsentDecision)
	group.Post("/token", handler.Token)
	group.Get("/userinfo", handler.UserInfo)
	group.Post("/userinfo", handler.UserInfo)
	group.Get("/jwks.json", handler.JWKS)
	group.Post("/revoke", handler.Revoke)
}

func registerDefaultOIDCProvider(engine *fiber.App) {
	handler, err := oidchttp.New(oidcproviderservice.DefaultProvider, func(c fiber.Ctx) core.Authentication {
		userID := fiber.Locals[uint64](c, "userId")
		authTime := fiber.Locals[int64](c, "authTime")
		if userID == 0 {
			return core.Authentication{}
		}
		auth := core.Authentication{UserID: fmt.Sprint(userID), AuthID: fiber.Locals[string](c, "authId")}
		if authTime > 0 {
			auth.AuthTime = time.Unix(authTime, 0)
		}
		return auth
	})
	if err != nil {
		panic(err)
	}
	handler.WithInteractions(oidcproviderservice.DefaultInteractions{}, time.Now, nil)
	RegisterOIDCProvider(engine, handler)
}
