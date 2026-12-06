// Package redisconnect owns the process-wide Redis client and its shutdown.
package redisconnect

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/redis/go-redis/v9"
)

const timeout = 2 * time.Second

type Connection struct {
	Client *redis.Client
	Prefix string
}

var mu sync.Mutex
var active *Connection

// Connect returns the shared pool, or an empty connection in memory mode.
// A failed initialization can be retried. Callers do not own the client.
func Connect(ctx context.Context) (Connection, error) {
	mu.Lock()
	defer mu.Unlock()
	if active != nil {
		return *active, nil
	}
	var conn Connection
	driver := strings.ToLower(strings.TrimSpace(preferences.GetString("cache.driver", "memory")))
	switch driver {
	case "memory":
	case "redis":
		conn.Prefix = strings.TrimSpace(preferences.GetString("cache.redis.prefix", "gooseforum"))
		if conn.Prefix == "" {
			return Connection{}, errors.New("cache.redis.prefix must not be empty")
		}
		options, err := redisOptions(preferences.GetString("cache.redis.url", "redis://127.0.0.1:6379/0"))
		if err != nil {
			return Connection{}, err
		}
		client := redis.NewClient(options)
		probe, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if err := client.Ping(probe).Err(); err != nil {
			_ = client.Close()
			return Connection{}, fmt.Errorf("connect Redis: %w", err)
		}
		conn.Client = client
		closer.BindPriority(closer.PriorityCache, client)
	default:
		return Connection{}, fmt.Errorf("unsupported cache.driver %q (available: memory, redis)", driver)
	}
	active = &conn
	return conn, nil
}

func redisOptions(rawURL string) (*redis.Options, error) {
	options, err := redis.ParseURL(strings.TrimSpace(rawURL))
	if err != nil {
		// Parse errors can contain the URL, including credentials.
		return nil, errors.New("invalid cache.redis.url")
	}
	options.ContextTimeoutEnabled = true
	// A lost response to a successful Take or update must not replay the write.
	options.MaxRetries = -1
	options.DialerRetries = 1
	options.DialTimeout = timeout
	options.ReadTimeout = timeout
	options.WriteTimeout = timeout
	return options, nil
}
