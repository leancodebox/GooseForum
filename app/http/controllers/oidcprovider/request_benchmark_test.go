package oidcprovider_test

import (
	"net"
	"testing"

	"github.com/gofiber/fiber/v3"
	core "github.com/leancodebox/GooseForum/app/bundles/oidcprovider"
	oidchttp "github.com/leancodebox/GooseForum/app/http/controllers/oidcprovider"
	"github.com/valyala/fasthttp"
)

// RFC 7009 revocation of an unknown token is a successful, repeatable operation.
func BenchmarkRevocation(b *testing.B) {
	provider, _, _ := newFixture(b, core.ClientSecretBasic)
	h, err := oidchttp.New(func() (*core.Provider, error) { return provider, nil }, nil)
	if err != nil {
		b.Fatal(err)
	}
	app := fiber.New(fiber.Config{Immutable: true, StreamRequestBody: true, BodyLimit: 16 << 20, ReadBufferSize: 64 << 10})
	app.Post("/oauth2/revoke", h.Revoke)
	prepare := func(req *fasthttp.Request) {
		req.SetRequestURI("/oauth2/revoke")
		req.SetHost("forum.example")
		req.Header.SetMethod("POST")
		req.Header.SetContentType("application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Basic Y2xpZW50OnNlY3JldA==")
		req.SetBodyString("token=previously-revoked&token_type_hint=access_token")
	}
	b.Run("Handler", func(b *testing.B) {
		handle := app.Handler()
		var ctx fasthttp.RequestCtx
		b.ReportAllocs()
		for b.Loop() {
			ctx.Request.Reset()
			ctx.Response.Reset()
			prepare(&ctx.Request)
			handle(&ctx)
			if ctx.Response.StatusCode() != 200 {
				b.Fatal(ctx.Response.String())
			}
		}
	})
	b.Run("TCP", func(b *testing.B) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			b.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
		client := fasthttp.HostClient{Addr: ln.Addr().String()}
		defer func() {
			client.CloseIdleConnections()
			app.Shutdown()
			if err := <-done; err != nil {
				b.Error(err)
			}
		}()
		b.ReportAllocs()
		b.RunParallel(func(pb *testing.PB) {
			var req fasthttp.Request
			var res fasthttp.Response
			prepare(&req)
			for pb.Next() {
				if err := client.Do(&req, &res); err != nil || res.StatusCode() != 200 {
					b.Errorf("%v %s", err, res.String())
					return
				}
			}
		})
	})
}
