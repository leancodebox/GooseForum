package shadow

import (
	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/routegroup"
)

func (r *Registry) RegisterRoutes(register func(*routegroup.Group)) {
	r.routes = append(r.routes, register)
}

func (r *Registry) MountRoutes(engine *fiber.App) {
	for _, register := range r.routes {
		// Each callback's middleware applies only to its own routes.
		register(routegroup.New(engine, "/api/shadow"))
	}
}
