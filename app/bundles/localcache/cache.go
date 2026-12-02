// Package localcache provides independent, process-local caches.
package localcache

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/internal/cachecore"
)

type Cache[V any] interface {
	Get(context.Context, string) (V, bool, error)
	Set(context.Context, string, V, time.Duration) error
	Take(context.Context, string) (V, bool, error)
	GetOrLoad(context.Context, string, time.Duration, func(context.Context) (V, error)) (V, error)
	Delete(context.Context, string) error
	Clear(context.Context) error
}

// New creates a private cache. The name identifies it in logs.
func New[V any](name string, maxEntries uint64) Cache[V] {
	b := cachecore.NewMemory[V](maxEntries)
	return cachecore.New(name, b)
}
