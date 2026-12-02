package sharedcache

import (
	"strings"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/internal/cachecore"
)

type Cache[V any] = cachecore.Cache[V]
type Change[V any] = cachecore.Change[V]
type UpdateFunc[V any] = cachecore.UpdateFunc[V]

var (
	ErrInvalidTTL = cachecore.ErrInvalidTTL
	ErrNotFound   = cachecore.ErrNotFound
)

// Keep leaves the entry and its deadline unchanged, including on a miss.
func Keep[V any]() Change[V] { return cachecore.Keep[V]() }

// Replace changes the value without moving the original expiration deadline.
func Replace[V any](value V) Change[V] { return cachecore.Replace[V](value) }

// SetTTL creates or replaces an entry with a new positive TTL.
func SetTTL[V any](value V, ttl time.Duration) Change[V] { return cachecore.SetTTL[V](value, ttl) }

// Remove deletes the entry. A missing entry is already removed.
func Remove[V any]() Change[V] { return cachecore.Remove[V]() }

// New can be declared before startup. First use validates the deployment choice before binding.
func New[V any](name string, maxEntries uint64) Cache[V] {
	if strings.TrimSpace(name) == "" || name == stateNamespace {
		panic("sharedcache: invalid cache namespace")
	}
	backend := sync.OnceValue(func() cachecore.Backend[V] {
		if selection.redis != nil {
			return newRedisBackend[V](selection.redis, selection.prefix, name)
		}
		return cachecore.NewMemory[V](maxEntries)
	})
	return cachecore.NewLazy(name, func() (cachecore.Backend[V], error) {
		if err := ConfigureFromPreferences(); err != nil {
			return nil, err
		}
		return backend(), nil
	})
}
