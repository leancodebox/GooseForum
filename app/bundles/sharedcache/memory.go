package sharedcache

import (
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

type memoryBackend[V any] struct {
	maxEntries uint64
	once       sync.Once
	cache      *ttlcache.Cache[string, V]
}

func (b *memoryBackend[V]) init() {
	b.once.Do(func() {
		capacity := b.maxEntries
		if capacity == 0 {
			capacity = cacheconfig.Current().DefaultLocal
		}
		b.cache = ttlcache.New[string, V](
			ttlcache.WithCapacity[string, V](capacity),
			ttlcache.WithDisableTouchOnHit[string, V](),
		)
		go b.cache.Start()
		closer.RegisterPriority(closer.PriorityCache, func() error {
			b.cache.Stop()
			return nil
		})
	})
}

func (b *memoryBackend[V]) Clear() error {
	b.init()
	b.cache.DeleteAll()
	return nil
}

func (b *memoryBackend[V]) Get(key string) (V, bool, error) {
	b.init()
	if item := b.cache.Get(key); item != nil {
		return item.Value(), true, nil
	}
	return *new(V), false, nil
}

func (b *memoryBackend[V]) Take(key string) (V, bool, error) {
	b.init()
	if item, found := b.cache.GetAndDelete(key); found {
		return item.Value(), true, nil
	}
	return *new(V), false, nil
}

func (b *memoryBackend[V]) DeletePrefix(prefix string) error {
	b.init()
	var keys []string
	b.cache.Range(func(item *ttlcache.Item[string, V]) bool {
		if strings.HasPrefix(item.Key(), prefix) {
			keys = append(keys, item.Key())
		}
		return true
	})
	for _, key := range keys {
		b.cache.Delete(key)
	}
	return nil
}

func (b *memoryBackend[V]) Set(key string, value V, ttl time.Duration) error {
	b.init()
	b.cache.Set(key, value, ttl)
	slog.Debug("sharedcache: memory set", "key", key, "ttl", ttl)
	return nil
}

func (b *memoryBackend[V]) UpdateIfPresent(key string, update func(V) V, ttl time.Duration) (bool, error) {
	b.init()
	item := b.cache.Get(key)
	if item == nil {
		return false, nil
	}
	b.cache.Set(key, update(item.Value()), ttl)
	slog.Debug("sharedcache: memory updated", "key", key, "ttl", ttl)
	return true, nil
}

func (b *memoryBackend[V]) Delete(key string) error {
	b.init()
	b.cache.Delete(key)
	slog.Debug("sharedcache: memory deleted", "key", key)
	return nil
}
