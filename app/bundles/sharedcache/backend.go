// Package sharedcache owns process-local and shared business caches.
package sharedcache

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/redis/go-redis/v9"
)

// Backend operates within one cache namespace. Clear and DeletePrefix must not
// affect other namespaces. UpdateIfPresent must not create a missing entry.
// Implementations own serialization, expiration and backend-specific concurrency.
type Backend[V any] interface {
	Get(string) (V, bool, error)
	// Take must atomically retrieve and remove a live entry across all backend clients.
	Take(string) (V, bool, error)
	Set(string, V, time.Duration) error
	Delete(string) error
	DeletePrefix(string) error
	Clear() error
	UpdateIfPresent(string, func(V) V, time.Duration) (bool, error)
}

func configuredDriver() string {
	return strings.ToLower(strings.TrimSpace(preferences.GetString("cache.driver", "memory")))
}

type backendSelection struct {
	mu         sync.RWMutex
	driver     string
	configured bool
	redis      *redis.Client
	prefix     string
}

var selection = &backendSelection{driver: "memory"}

// ConfigureFromPreferences freezes the backend choice before serving requests.
// Failed configuration can be retried; later preference changes are ignored.
func ConfigureFromPreferences() error {
	return selection.configure(configuredDriver())
}

func (s *backendSelection) configure(driver string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.configured {
		return nil
	}
	switch driver {
	case "memory":
	case "redis":
		prefix := strings.TrimSpace(preferences.GetString("cache.redis.prefix", "gooseforum"))
		if prefix == "" {
			return fmt.Errorf("cache.redis.prefix must not be empty")
		}
		client, err := connectRedis(preferences.GetString("cache.redis.url", defaultRedisURL), prefix)
		if err != nil {
			return err
		}
		closer.BindPriority(closer.PriorityCache, client)
		s.redis, s.prefix = client, prefix
	default:
		return fmt.Errorf("unsupported cache.driver %q (available: memory, redis)", driver)
	}
	s.driver, s.configured = driver, true
	return nil
}

func selectedRedis(name string) (*redis.Client, string) {
	selection.mu.RLock()
	defer selection.mu.RUnlock()
	if selection.redis == nil {
		return nil, ""
	}
	return selection.redis, redisNamespace(selection.prefix, name)
}

func newBackend[V any](name string, maxEntries uint64) (Backend[V], error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("sharedcache: cache name is required")
	}
	if name == sessionCacheNamespace || name == stateNamespace || strings.HasPrefix(name, stateNamespace+stateImportSuffix) {
		return nil, fmt.Errorf("sharedcache: cache namespace %q is reserved", name)
	}
	selection.mu.RLock()
	defer selection.mu.RUnlock()
	switch selection.driver {
	case "memory":
		return &memoryBackend[V]{maxEntries: maxEntries}, nil
	case "redis":
		return newRedisBackend[V](selection.redis, selection.prefix, name), nil
	default:
		return nil, fmt.Errorf("unsupported cache driver %q", selection.driver)
	}
}

// NewLocal builds a cache that always uses process-local memory.
func NewLocal[V any](name string, maxEntries uint64) *Cache[V] {
	return NewWithBackend(name, &memoryBackend[V]{maxEntries: maxEntries})
}
