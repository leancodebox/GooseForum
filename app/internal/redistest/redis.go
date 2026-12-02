// Package redistest probes an optional Redis service for integration tests.
package redistest

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func Probe(t testing.TB) (string, *redis.Options) {
	t.Helper()
	url := os.Getenv("GOOSEFORUM_TEST_REDIS_URL")
	if url == "" {
		url = "redis://127.0.0.1:6379/0"
	}
	options, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal("invalid GOOSEFORUM_TEST_REDIS_URL")
	}
	options.ContextTimeoutEnabled = true
	options.MaxRetries = -1
	options.DialerRetries = 1
	probe := redis.NewClient(options)
	defer probe.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := probe.Ping(ctx).Err(); err != nil {
		var serverError redis.Error
		if errors.As(err, &serverError) {
			t.Fatalf("Redis rejected the probe: %v", err)
		}
		t.Skipf("Redis integration test requires a reachable Redis server: %v", err)
	}
	return url, options
}
