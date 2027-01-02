// Package sharedcache selects cache and state storage from the deployment configuration.
package sharedcache

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
	"github.com/redis/go-redis/v9"
)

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
	conn, err := redisconnect.Connect(context.Background())
	if err != nil {
		return err
	}
	if conn.Client != nil {
		ctx, cancel := redisContext(context.Background())
		defer cancel()
		if err := conn.Client.HPTTL(ctx, redisNamespace(conn.Prefix, "startup-check"), redisEntry).Err(); err != nil {
			return fmt.Errorf("check Redis cache connection (Redis 7.4 or newer required): %w", err)
		}
		selection.redis, selection.prefix = conn.Client, conn.Prefix
		selection.state = redisStateStore{newRedisBackend[[]byte](conn.Client, conn.Prefix, stateNamespace)}
	}
	// Publish immutable backend fields to all cache readers.
	selection.configured.Store(true)
	return nil
}

// SingleInstance permits process-local invalidation only after successful configuration.
func SingleInstance() bool {
	return ConfigureFromPreferences() == nil && selection.redis == nil
}
