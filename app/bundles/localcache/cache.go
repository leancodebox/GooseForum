// Package localcache provides independent, process-local caches.
package localcache

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"golang.org/x/sync/singleflight"
)

type Cache[V any] interface {
	Get(context.Context, string) (V, bool, error)
	Set(context.Context, string, V, time.Duration) error
	Take(context.Context, string) (V, bool, error)
	GetOrLoad(context.Context, string, time.Duration, func(context.Context) (V, error)) (V, error)
	Delete(context.Context, string) error
	Clear(context.Context) error
}

var ErrInvalidTTL = errors.New("TTL must be positive")

type cache[V any] struct {
	name  string
	items func() *ttlcache.Cache[string, V]
	loads singleflight.Group
}

// New creates a private cache. Handles with the same name have independent entries.
func New[V any](name string, maxEntries uint64) Cache[V] {
	if maxEntries == 0 {
		maxEntries = cacheconfig.Current().DefaultLocal
	}
	open := sync.OnceValue(func() *ttlcache.Cache[string, V] {
		items := ttlcache.New[string, V](
			ttlcache.WithCapacity[string, V](maxEntries),
			ttlcache.WithDisableTouchOnHit[string, V](),
		)
		go items.Start()
		closer.RegisterPriority(closer.PriorityCache, func() error {
			items.Stop()
			return nil
		})
		return items
	})
	return &cache[V]{name: name, items: open}
}

func (c *cache[V]) Get(ctx context.Context, key string) (V, bool, error) {
	var zero V
	if err := ctx.Err(); err != nil {
		return zero, false, err
	}
	if item := c.items().Get(key); item != nil {
		return item.Value(), true, nil
	}
	return zero, false, nil
}

func (c *cache[V]) Set(ctx context.Context, key string, value V, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("localcache %q: %w", c.name, ErrInvalidTTL)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	c.items().Set(key, value, ttl)
	return nil
}

func (c *cache[V]) Take(ctx context.Context, key string) (V, bool, error) {
	var zero V
	if err := ctx.Err(); err != nil {
		return zero, false, err
	}
	if item, found := c.items().GetAndDelete(key); found {
		return item.Value(), true, nil
	}
	return zero, false, nil
}

func (c *cache[V]) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.items().Delete(key)
	return nil
}

func (c *cache[V]) Clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.items().DeleteAll()
	return nil
}

func (c *cache[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	var zero V
	if ttl <= 0 {
		return zero, fmt.Errorf("localcache %q: %w", c.name, ErrInvalidTTL)
	}
	if value, found, err := c.Get(ctx, key); found || err != nil {
		return value, err
	}
	result, err, _ := c.loads.Do(key, func() (any, error) {
		if value, found, err := c.Get(ctx, key); found || err != nil {
			return &value, err
		}
		value, err := load(ctx)
		if err != nil {
			return nil, err
		}
		return &value, c.Set(ctx, key, value, ttl)
	})
	if err != nil {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return *result.(*V), nil
}
