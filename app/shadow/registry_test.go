package shadow

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/http/routegroup"
	"github.com/spf13/cobra"
)

func TestRouteGroups(t *testing.T) {
	var r Registry
	engine := fiber.New(fiber.Config{DisableHeadAutoRegister: true})
	r.MountRoutes(engine)
	if len(engine.GetRoutes(true)) != 0 {
		t.Fatal("empty registry added routes")
	}
	ok := func(c fiber.Ctx) { c.Status(http.StatusNoContent) }
	engine.Get("/ping", ok)
	r.RegisterRoutes(func(g *routegroup.Group) {
		g.Use(func(c fiber.Ctx) { c.Status(http.StatusUnauthorized) })
		g.Get("/private", ok)
	})
	r.RegisterRoutes(func(g *routegroup.Group) { g.Get("/ping", ok) })
	r.MountRoutes(engine)
	for path, want := range map[string]int{
		"/ping": 204, "/private": 404, "/api/shadow/private": 401, "/api/shadow/ping": 204,
	} {
		w := httptest.NewRecorder()
		adaptor.FiberApp(engine)(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("GET %s: got %d, want %d", path, w.Code, want)
		}
	}
}

func TestCommands(t *testing.T) {
	var r Registry
	root := &cobra.Command{Use: "gooseforum"}
	r.MountCommands(root)
	if root.HasSubCommands() {
		t.Fatal("empty registry added a command")
	}
	builtin := &cobra.Command{Use: "serve"}
	root.AddCommand(builtin)
	local := &cobra.Command{Use: "serve [port]", Aliases: []string{"start"}}
	r.RegisterCommand(local)
	r.MountCommands(root)
	if got, _, _ := root.Find([]string{"serve"}); got != builtin {
		t.Fatal("replaced built-in command")
	}
	if got, _, _ := root.Find([]string{"shadow", "start"}); got != local {
		t.Fatal("local command not found")
	}
	for _, cmd := range []*cobra.Command{
		{Use: "serve"},
		{Use: "start"},
		{Use: "other", Aliases: []string{"serve"}},
		{Use: "self", Aliases: []string{"self"}},
		{Use: "repeat", Aliases: []string{"alias", "alias"}},
		{Use: "help"},
	} {
		t.Run(cmd.Use, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("expected a registration conflict")
				}
			}()
			r.RegisterCommand(cmd)
		})
	}
}

func TestWorkerLifetime(t *testing.T) {
	var r Registry
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if r.Start(ctx) != nil {
		t.Fatal("empty registry started workers")
	}
	started := make(chan struct{}, 2)
	stopped := make(chan struct{}, 2)
	for range 2 {
		r.OnStart(func(ctx context.Context) {
			started <- struct{}{}
			<-ctx.Done()
			stopped <- struct{}{}
		})
	}
	done := r.Start(ctx)
	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("workers did not start independently")
		}
	}
	cancel()
	select {
	case <-done:
		if len(stopped) != 2 {
			t.Fatal("returned before both workers stopped")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("workers did not stop on cancellation")
	}
	if r.Start(ctx) != nil {
		t.Fatal("started workers during shutdown")
	}
}
