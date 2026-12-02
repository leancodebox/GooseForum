package sharedcache

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

type memoryBackend[V any] struct {
	mu         sync.Mutex
	loads      loadGroup[V]
	maxEntries uint64
	once       sync.Once
	cache      *ttlcache.Cache[string, *V]
}

func (b *memoryBackend[V]) init() {
	b.once.Do(func() {
		capacity := b.maxEntries
		if capacity == 0 {
			capacity = cacheconfig.Current().DefaultLocal
		}
		b.cache = ttlcache.New[string, *V](
			ttlcache.WithCapacity[string, *V](capacity),
			ttlcache.WithDisableTouchOnHit[string, *V](),
		)
		go b.cache.Start()
		closer.RegisterPriority(closer.PriorityCache, func() error {
			b.cache.Stop()
			return nil
		})
	})
}

func (b *memoryBackend[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	if value, found, err := b.Get(ctx, key); found || err != nil {
		return value, err
	}
	return b.loads.Do(ctx, key, func() (V, error) {
		if value, found, err := b.Get(ctx, key); found || err != nil {
			return value, err
		}
		value, err := load(ctx)
		if err != nil {
			return *new(V), err
		}
		if err := ctx.Err(); err != nil {
			return *new(V), err
		}
		return value, b.Set(ctx, key, value, ttl)
	})
}

func (b *memoryBackend[V]) Get(_ context.Context, key string) (V, bool, error) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	if item := b.cache.Get(key); item != nil && item.Value() != nil {
		return *item.Value(), true, nil
	}
	return *new(V), false, nil
}

func (b *memoryBackend[V]) Set(_ context.Context, key string, v V, ttl time.Duration) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cache.Set(key, &v, ttl)
	return nil
}

func (b *memoryBackend[V]) Take(_ context.Context, key string) (V, bool, error) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	if item, ok := b.cache.GetAndDelete(key); ok && item.Value() != nil {
		return *item.Value(), true, nil
	}
	return *new(V), false, nil
}

func (b *memoryBackend[V]) Delete(ctx context.Context, key string) error {
	_, _, err := b.Take(ctx, key)
	return err
}

func (b *memoryBackend[V]) Clear(_ context.Context) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cache.DeleteAll()
	return nil
}

func (b *memoryBackend[V]) DeletePrefix(_ context.Context, prefix string) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, k := range b.cache.Keys() {
		if strings.HasPrefix(k, prefix) {
			b.cache.Delete(k)
		}
	}
	return nil
}

func (b *memoryBackend[V]) Update(ctx context.Context, key string, fn UpdateFunc[V]) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	item := b.cache.Get(key)
	found := item != nil && item.Value() != nil
	var v V
	if found {
		v = *item.Value()
	}
	change, err := fn(v, found)
	if err != nil {
		return err
	}
	if err = change.validate(found); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	switch change.kind {
	case preserveDeadline:
		if item.IsExpired() {
			return ErrNotFound
		}
		// Update the value in place to retain the exact eviction deadline.
		*item.Value() = change.value
	case newDeadline:
		b.cache.Set(key, &change.value, change.ttl)
	case deleteEntry:
		b.cache.Delete(key)
	default:
		if !found && item != nil {
			b.cache.Delete(key)
		}
	}
	return nil
}
