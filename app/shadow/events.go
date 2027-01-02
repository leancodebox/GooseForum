package shadow

import (
	"context"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/watermill/components/cqrs"
	paniclog "github.com/leancodebox/GooseForum/app/bundles/recovery"
)

// OnEvent collects typed subscriptions before the shared router starts.
func OnEvent[T any](r *Registry, name string, handle func(context.Context, *T) error) {
	name = strings.TrimSpace(name)
	if name == "" || handle == nil {
		panic("shadow: event handler requires a name and callback")
	}
	id := "shadow." + name
	for _, h := range r.handlers {
		if h.HandlerName() == id {
			panic("shadow: duplicate event handler: " + name)
		}
	}
	r.handlers = append(r.handlers, cqrs.NewEventHandler(id, func(ctx context.Context, event *T) error {
		// A panic must not cause the in-memory subscriber to redeliver forever.
		defer paniclog.Recover("shadow event", "handler", id)
		return handle(ctx, event)
	}))
}

func (r *Registry) EventHandlers() []cqrs.EventHandler {
	return slices.Clone(r.handlers)
}
