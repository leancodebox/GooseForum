package middleware

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/valyala/fasthttp"
)

func TestAgentTokenManagementRejectsCrossOriginAndFormCommands(t *testing.T) {
	for _, tc := range []struct {
		origin, contentType, site string
		want                      int
	}{
		{"https://forum.example", "application/json", "same-origin", 200},
		{"https://attacker.example", "application/json", "cross-site", 403},
		{"", "application/x-www-form-urlencoded", "", 403},
		{"null", "application/json", "", 403},
	} {
		router := fiber.New()
		router.Post("/tokens", AgentTokenManagement, func(c fiber.Ctx) { c.Status(200) })
		req := httptest.NewRequest("POST", "https://forum.example/tokens", strings.NewReader("{}"))
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Content-Type", tc.contentType)
		req.Header.Set("Sec-Fetch-Site", tc.site)
		out := httptest.NewRecorder()
		adaptor.FiberApp(router)(out, req)
		if out.Code != tc.want {
			t.Errorf("origin %s content %s: %d, want %d", tc.origin, tc.contentType, out.Code, tc.want)
		}
	}
}

func TestLimitJSONBody(t *testing.T) {
	const body = `{"id":42}`
	app := fiber.New(fiber.Config{StreamRequestBody: true, Immutable: true})
	app.Post("/", LimitJSONBody(int64(len(body))), func(c fiber.Ctx) error {
		var input struct{ ID int }
		if err := c.Bind().JSON(&input); err != nil || input.ID != 42 {
			t.Errorf("lost body: %v %v", input, err)
		}
		return c.SendStatus(204)
	})
	handle := app.Handler()
	for _, s := range []string{body, body + " "} {
		var raw fasthttp.RequestCtx
		raw.Request.SetRequestURI("/")
		raw.Request.Header.SetMethod("POST")
		raw.Request.Header.SetContentType("application/json")
		raw.Request.SetBodyStream(strings.NewReader(s), -1)
		handle(&raw)
		want := 204
		if s != body {
			want = 413
		}
		if raw.Response.StatusCode() != want {
			t.Errorf("body %q: %s", s, raw.Response.String())
		}
		raw.Request.Reset()
	}
}

func TestLimitCompressedJSON(t *testing.T) {
	app := fiber.New(fiber.Config{StreamRequestBody: true})
	app.Post("/", LimitJSONBody(128), func(c fiber.Ctx) error { return c.SendStatus(204) })
	var raw fasthttp.RequestCtx
	raw.Request.SetRequestURI("/")
	raw.Request.Header.SetMethod("POST")
	raw.Request.Header.SetContentType("application/json")
	raw.Request.Header.Set("Content-Encoding", "gzip")
	raw.Request.SetBody(fasthttp.AppendGzipBytes(nil, []byte("{}"+strings.Repeat(" ", 200))))
	app.Handler()(&raw)
	if raw.Response.StatusCode() != 413 {
		t.Fatal(raw.Response.String())
	}
}
