// Package shadow is the workspace for site-local extensions.
// Add registrations in your own .go files, not in this file.
package shadow

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/shadow"
	"github.com/spf13/cobra"
)

// RegisterRoutes adds routes under /api/shadow. Apply authentication explicitly.
func RegisterRoutes(register func(*gin.RouterGroup)) {
	shadow.Local.RegisterRoutes(register)
}

// RegisterCommand adds a subcommand of "gooseforum shadow".
func RegisterCommand(cmd *cobra.Command) {
	shadow.Local.RegisterCommand(cmd)
}

// OnEvent subscribes to a process-local event. Handlers may run concurrently.
func OnEvent[T any](name string, handle func(context.Context, *T) error) {
	shadow.OnEvent(&shadow.Local, name, handle)
}

// PublishEvent queues an event without waiting for handlers to complete.
func PublishEvent[T any](ctx context.Context, event *T) error {
	if event == nil {
		return errors.New("shadow: cannot publish a nil event")
	}
	return eventbus.PublishE(ctx, event)
}

// OnStart runs a worker after server initialization. Return when ctx is canceled.
func OnStart(run func(context.Context)) {
	shadow.Local.OnStart(run)
}
