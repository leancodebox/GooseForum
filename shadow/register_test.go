package shadow

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

func TestRouteGroups(t *testing.T) {
	saved := routes
	t.Cleanup(func() { routes = saved })
	routes = nil
	engine := gin.New()
	MountRoutes(engine)
	if len(engine.Routes()) != 0 {
		t.Fatal("empty registry added routes")
	}
	ok := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	engine.GET("/ping", ok)
	RegisterRoutes(func(g *gin.RouterGroup) {
		g.Use(func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) })
		g.GET("/private", ok)
	})
	RegisterRoutes(func(g *gin.RouterGroup) { g.GET("/ping", ok) })
	MountRoutes(engine)
	for path, want := range map[string]int{
		"/ping": 204, "/private": 404, "/api/shadow/private": 401, "/api/shadow/ping": 204,
	} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("GET %s: got %d, want %d", path, w.Code, want)
		}
	}
}

func TestCommands(t *testing.T) {
	saved := commands
	t.Cleanup(func() { commands = saved })
	commands = &cobra.Command{Use: "shadow"}
	root := &cobra.Command{Use: "gooseforum"}
	MountCommands(root)
	if root.HasSubCommands() {
		t.Fatal("empty registry added a command")
	}
	builtin := &cobra.Command{Use: "serve"}
	root.AddCommand(builtin)
	local := &cobra.Command{Use: "serve [port]", Aliases: []string{"start"}}
	RegisterCommand(local)
	MountCommands(root)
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
			RegisterCommand(cmd)
		})
	}
}
