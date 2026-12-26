package shadow

import (
	"context"
	"sync"

	paniclog "github.com/leancodebox/GooseForum/app/bundles/recovery"
)

func (r *Registry) OnStart(run func(context.Context)) {
	r.workers = append(r.workers, run)
}

// Start returns nil when there are no workers to drain during shutdown.
func (r *Registry) Start(ctx context.Context) <-chan struct{} {
	if len(r.workers) == 0 || ctx.Err() != nil {
		return nil
	}
	done := make(chan struct{})
	var workers sync.WaitGroup
	for _, run := range r.workers {
		workers.Go(func() {
			defer paniclog.Recover("shadow")
			run(ctx)
		})
	}
	go func() {
		workers.Wait()
		close(done)
	}()
	return done
}
