package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestGothTransport(t *testing.T) {
	type key struct{}
	app := fiber.New(fiber.Config{Immutable: true})
	app.Get("/auth/:provider", func(c fiber.Ctx) error {
		c.SetContext(context.WithValue(c.Context(), key{}, "session"))
		req, err := gothRequest(c)
		if err != nil {
			return err
		}
		if req.Context().Value(key{}) != "session" || req.URL.Query().Get("provider") != "github" || req.URL.Query().Get("state") != "a+b" {
			t.Errorf("lost OAuth request state: %s", req.URL)
		}
		w := &oauthWriter{Ctx: c, headers: make(http.Header)}
		defer w.flush()
		for _, name := range []string{"flow", "goth"} {
			http.SetCookie(w, &http.Cookie{Name: name, Value: "v", HttpOnly: true})
		}
		return c.Redirect().Status(303).To("/login")
	})
	res, err := app.Test(httptest.NewRequest("GET", "/auth/github?provider=other&state=a%2Bb", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 303 || len(res.Cookies()) != 2 || res.Header.Get("Location") != "/login" {
		t.Fatal(res.StatusCode, res.Header)
	}
}
