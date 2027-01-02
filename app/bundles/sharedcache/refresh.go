package sharedcache

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/recovery"
)

// Refreshing serves the last successful value during the final fifth of its
// TTL while a bounded background load runs. Expiry and explicit invalidation
// always force a fresh read. Loaders must not retain mutable request state.
type Refreshing[V any] struct {
	store      Cache[refreshValue[V]]
	ttl        time.Duration
	name       string
	mu         sync.Mutex
	running    map[string]bool
	retryAfter time.Time
	ctx        context.Context
	cancel     context.CancelFunc
	registered sync.Once
	wg         sync.WaitGroup
}

type refreshValue[V any] struct {
	Value     V
	RefreshAt time.Time
	Token     string
}

func NewRefreshing[V any](name string, capacity uint64, ttl time.Duration) *Refreshing[V] {
	return refreshing(name, ttl, New[refreshValue[V]](name, capacity))
}

func NewLocalRefreshing[V any](name string, capacity uint64, ttl time.Duration) *Refreshing[V] {
	return refreshing(name, ttl, NewLocal[refreshValue[V]](name, capacity))
}

func refreshing[V any](name string, ttl time.Duration, store Cache[refreshValue[V]]) *Refreshing[V] {
	ctx, cancel := context.WithCancel(context.Background())
	return &Refreshing[V]{ctx: ctx, cancel: cancel, name: name, ttl: ttl, store: store, running: make(map[string]bool)}
}

func (c *Refreshing[V]) stop() error {
	c.mu.Lock()
	c.cancel()
	c.mu.Unlock()
	c.wg.Wait()
	return nil
}

func (c *Refreshing[V]) Clear(ctx context.Context) error { return c.store.Clear(ctx) }

func (c *Refreshing[V]) snapshot(v V) refreshValue[V] {
	return refreshValue[V]{Value: v, RefreshAt: time.Now().Add(c.ttl - c.ttl/5), Token: uuid.NewString()}
}

func (c *Refreshing[V]) GetOrLoad(ctx context.Context, key string, load func(context.Context) (V, error)) (V, error) {
	// Keep the namespace for cross-version clears but separate the wire format.
	key = "refresh:" + key
	get := func() (refreshValue[V], error) {
		return c.store.GetOrLoad(ctx, key, c.ttl, func(ctx context.Context) (refreshValue[V], error) {
			v, err := load(ctx)
			if err != nil {
				return refreshValue[V]{}, err
			}
			return c.snapshot(v), nil
		})
	}
	entry, err := get()
	if errors.Is(err, errLoadChanged) {
		entry, err = get()
	}
	if err == nil && !time.Now().Before(entry.RefreshAt) {
		c.schedule(key, entry.Token, load)
	}
	return entry.Value, err
}

func (c *Refreshing[V]) schedule(key, token string, load func(context.Context) (V, error)) {
	c.registered.Do(func() { closer.RegisterPriority(closer.PriorityProducer, c.stop) })
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil || c.running[key] || len(c.running) >= 4 || time.Now().Before(c.retryAfter) {
		return
	}
	c.running[key] = true
	c.wg.Go(func() {
		defer recovery.Recover("cache refresh")
		failed := true
		defer func() {
			c.mu.Lock()
			delete(c.running, key)
			if failed {
				c.retryAfter = time.Now().Add(min(time.Second, c.ttl/5))
			}
			c.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(c.ctx, min(c.ttl, 5*time.Second))
		defer cancel()
		value, err := load(ctx)
		if err == nil && ctx.Err() == nil {
			next := c.snapshot(value)
			err = c.store.Update(ctx, key, func(current refreshValue[V], found bool) (Change[refreshValue[V]], error) {
				if !found || current.Token != token {
					return Keep[refreshValue[V]](), errLoadChanged
				}
				return SetTTL(next, c.ttl), nil
			})
		}
		failed = err != nil && !errors.Is(err, errLoadChanged) || ctx.Err() != nil
		if failed && c.ctx.Err() == nil {
			if err == nil {
				err = ctx.Err()
			}
			slog.Warn("refresh cache", "cache", c.name, "err", err)
		}
	})
}
