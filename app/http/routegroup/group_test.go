package routegroup

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestSiblingPermissions(t *testing.T) {
	app := fiber.New()
	api := New(app, "/api")
	ok := func(c fiber.Ctx) error { return c.SendStatus(204) }
	api.Get("public", ok)
	admin := api.Group("admin", func(c fiber.Ctx) error {
		if c.Get("Role") == "" {
			return c.SendStatus(401)
		}
		return c.Next()
	})
	for _, role := range []string{"users", "topics"} {
		admin.Group("", func(c fiber.Ctx) error {
			if c.Get("Role") != role {
				return c.SendStatus(403)
			}
			return c.Next()
		}).Post(role, ok)
	}
	for _, tc := range []struct {
		method, path, role string
		status             int
	}{
		{"GET", "/api/public", "", 204},
		{"POST", "/api/admin/users", "", 401},
		{"POST", "/api/admin/users", "users", 204},
		{"POST", "/api/admin/topics", "users", 403},
		{"POST", "/api/admin/topics", "topics", 204},
		{"POST", "/api/admin/users", "topics", 403},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Role", tc.role)
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.status {
			t.Errorf("%s as %q: status %d, want %d", tc.path, tc.role, res.StatusCode, tc.status)
		}
	}
}
