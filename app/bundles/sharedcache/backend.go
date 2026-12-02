// Package sharedcache selects cache and state storage from the deployment configuration.
package sharedcache

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/redis/go-redis/v9"
)

func configuredDriver() string {
	return strings.ToLower(strings.TrimSpace(preferences.GetString("cache.driver", "memory")))
}

type backendSelection struct {
	mu         sync.Mutex
	configured atomic.Bool
	redis      *redis.Client
	prefix     string
	state      State
}

var selection = &backendSelection{}

// ConfigureFromPreferences freezes the backend choice before serving requests.
// Failed configuration can be retried; later preference changes are ignored.
func ConfigureFromPreferences() error {
	if selection.configured.Load() {
		return nil
	}
	selection.mu.Lock()
	defer selection.mu.Unlock()
	if selection.configured.Load() {
		return nil
	}
	driver := configuredDriver()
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
		selection.redis, selection.prefix = client, prefix
		selection.state = redisStateStore{newRedisBackend[[]byte](client, prefix, stateNamespace)}
	default:
		return fmt.Errorf("unsupported cache.driver %q (available: memory, redis)", driver)
	}
	// Publish immutable backend fields to all cache readers.
	selection.configured.Store(true)
	return nil
}
