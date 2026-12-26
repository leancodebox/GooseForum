// Package shadow collects site-local extensions during Go package initialization.
package shadow

import (
	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

var (
	routes   []func(*gin.RouterGroup)
	commands = &cobra.Command{Use: "shadow", Short: "Site-local commands"}
)

// RegisterRoutes adds routes under /api/shadow. Apply authentication explicitly.
func RegisterRoutes(register func(*gin.RouterGroup)) {
	routes = append(routes, register)
}

// RegisterCommand adds a subcommand of "gooseforum shadow" during init.
func RegisterCommand(cmd *cobra.Command) {
	used := make(map[string]bool)
	for _, existing := range commands.Commands() {
		used[existing.Name()] = true
		for _, alias := range existing.Aliases {
			used[alias] = true
		}
	}
	for _, name := range append([]string{cmd.Name()}, cmd.Aliases...) {
		if name == "" || name == "help" {
			panic("shadow: invalid command name: " + name)
		}
		if used[name] {
			panic("shadow: duplicate command name: " + name)
		}
		used[name] = true
	}
	commands.AddCommand(cmd)
}

func MountRoutes(engine *gin.Engine) {
	for _, register := range routes {
		// A callback's Use must not affect other extensions.
		register(engine.Group("/api/shadow"))
	}
}

func MountCommands(root *cobra.Command) {
	if commands.HasSubCommands() {
		root.AddCommand(commands)
	}
}
