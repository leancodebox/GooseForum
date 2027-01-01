// Package webctx holds request policies shared by Fiber handlers.
package webctx

import (
	"mime"
	"net/url"

	"github.com/gofiber/fiber/v3"
)

func MediaType(c fiber.Ctx) string {
	t, _, _ := mime.ParseMediaType(c.Get("Content-Type"))
	return t
}

// CookieValue decodes cookies written with QueryEscape by existing clients.
func CookieValue(c fiber.Ctx, name string) string {
	value, _ := url.QueryUnescape(c.Cookies(name))
	return value
}

func SetAuthCookie(c fiber.Ctx, name, value string, age int, path string, secure bool) {
	c.Cookie(&fiber.Cookie{Name: name, Value: url.QueryEscape(value), MaxAge: age, Path: path, Secure: secure, HTTPOnly: true, SameSite: fiber.CookieSameSiteLaxMode})
}
