package cachecore

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

type memoryBackend[V any] struct {
	mu         sync.Mutex
	flights    map[string]*flight
	sequence   uint64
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

type flight struct {
	token string
	users int
}

func (b *memoryBackend[V]) BeginLoad(_ context.Context, key string) (V, bool, string, error) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	if item := b.cache.Get(key); item != nil {
		return *item.Value(), true, "", nil
	}
	if b.flights == nil {
		b.flights = make(map[string]*flight)
	}
	f := b.flights[key]
	if f == nil {
		b.sequence++
		f = &flight{token: strconv.FormatUint(b.sequence, 10)}
		b.flights[key] = f
	}
	f.users++
	return *new(V), false, f.token, nil
}

func (b *memoryBackend[V]) ReleaseLoad(key, token string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.flights[key]; f != nil && f.token == token {
		f.users--
		if f.users == 0 {
			delete(b.flights, key)
		}
	}
}

func (b *memoryBackend[V]) Fill(_ context.Context, key string, v V, ttl time.Duration, token string) (V, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.flights[key]; f == nil || f.token != token {
		return *new(V), ErrLoadChanged
	}
	b.cache.Set(key, &v, ttl)
	return v, nil
}

func (b *memoryBackend[V]) Get(_ context.Context, key string) (V, bool, error) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	if item := b.cache.Get(key); item != nil {
		return *item.Value(), true, nil
	}
	return *new(V), false, nil
}

func (b *memoryBackend[V]) Set(_ context.Context, key string, v V, ttl time.Duration) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.flights, key)
	b.cache.Set(key, &v, ttl)
	return nil
}

func (b *memoryBackend[V]) Take(_ context.Context, key string) (V, bool, error) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.flights, key)
	if item, ok := b.cache.GetAndDelete(key); ok {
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
	clear(b.flights)
	b.cache.DeleteAll()
	return nil
}

func (b *memoryBackend[V]) DeletePrefix(_ context.Context, prefix string) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	for k := range b.flights {
		if strings.HasPrefix(k, prefix) {
			delete(b.flights, k)
		}
	}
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
	var v V
	if item != nil {
		v = *item.Value()
	}
	change, err := fn(v, item != nil)
	if err != nil {
		return err
	}
	if err = Validate(change, item != nil); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	switch change.kind {
	case PreserveDeadline:
		if item.IsExpired() {
			return ErrNotFound
		}
		// Update the value in place to retain the exact eviction deadline.
		*item.Value() = change.value
	case NewDeadline:
		b.cache.Set(key, &change.value, change.ttl)
	case DeleteEntry:
		b.cache.Delete(key)
	}
	delete(b.flights, key)
	return nil
}
