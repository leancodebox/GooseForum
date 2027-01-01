// Package shadow is the workspace for site-local extensions.
// Add registrations in your own .go files, not in this file.
package shadow

import (
	"context"

	"github.com/leancodebox/GooseForum/app/http/routegroup"
	"github.com/leancodebox/GooseForum/app/shadow"
	"github.com/spf13/cobra"
)

// RegisterRoutes adds routes under /api/shadow. Apply authentication explicitly.
func RegisterRoutes(register func(*routegroup.Group)) {
	shadow.Local.RegisterRoutes(register)
}

// RegisterCommand adds a subcommand of "gooseforum shadow".
func RegisterCommand(cmd *cobra.Command) {
	shadow.Local.RegisterCommand(cmd)
}

// OnStart runs a worker after server initialization. Return when ctx is canceled.
func OnStart(run func(context.Context)) {
	shadow.Local.OnStart(run)
}
