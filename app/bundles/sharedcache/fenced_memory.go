package sharedcache

import (
	"context"
	"time"
)

// Fenced loads reserve an item in the same bounded TTL cache. Eviction,
// expiry or deletion removes that reservation, so a late load cannot recreate it.
type fencedMemory[V any] struct{ memoryBackend[V] }

func newFencedMemory[V any](capacity uint64) Cache[V] {
	return &fencedMemory[V]{memoryBackend[V]{maxEntries: capacity}}
}

func (b *fencedMemory[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	b.init()
	b.mu.Lock()
	item := b.cache.Get(key)
	if item == nil {
		// Set can reuse an expired item until the eviction worker removes it.
		b.cache.Delete(key)
		item = b.cache.Set(key, nil, ttl)
	} else if p := item.Value(); p != nil {
		value := *p
		b.mu.Unlock()
		return value, nil
	}
	b.mu.Unlock()

	value, err := load(ctx)
	if err != nil {
		// Other loaders can still fill this reservation until it expires.
		return *new(V), err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return *new(V), err
	}
	if current := b.cache.Get(key); current != item {
		return *new(V), errLoadChanged
	}
	if p := item.Value(); p != nil {
		return *p, nil
	}
	b.cache.Set(key, &value, ttl)
	return value, nil
}
