// Package routegroup attaches shared middleware to individual Fiber routes.
// Prefix middleware would also run on sibling groups sharing the same path.
package routegroup

import (
	"slices"

	"github.com/gofiber/fiber/v3"
)

type Group struct {
	router   fiber.Router
	handlers []any
}

func New(app *fiber.App, prefix string) *Group {
	return &Group{router: app.Group(prefix)}
}

func (g *Group) Group(prefix string, handlers ...any) *Group {
	return &Group{router: g.router.Group(prefix), handlers: slices.Concat(g.handlers, handlers)}
}

func (g *Group) Use(handlers ...any) *Group {
	g.handlers = append(g.handlers, handlers...)
	return g
}

func (g *Group) add(method, path string, handlers []any) *Group {
	chain := slices.Concat(g.handlers, handlers)
	g.router.Add([]string{method}, path, chain[0], chain[1:]...)
	return g
}

func (g *Group) Get(path string, handlers ...any) *Group {
	return g.add(fiber.MethodGet, path, handlers)
}

func (g *Group) Post(path string, handlers ...any) *Group {
	return g.add(fiber.MethodPost, path, handlers)
}

func (g *Group) Delete(path string, handlers ...any) *Group {
	return g.add(fiber.MethodDelete, path, handlers)
}

func (g *Group) Patch(path string, handlers ...any) *Group {
	return g.add(fiber.MethodPatch, path, handlers)
}

func (g *Group) Put(path string, handlers ...any) *Group {
	return g.add(fiber.MethodPut, path, handlers)
}

func (g *Group) Head(path string, handlers ...any) *Group {
	return g.add(fiber.MethodHead, path, handlers)
}
