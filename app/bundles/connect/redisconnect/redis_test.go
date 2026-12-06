package redisconnect

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisHonorsCallerDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	// The TCP connection succeeds, but the peer never answers a Redis command.
	options, err := redisOptions("redis://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(options)
	defer client.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := client.Ping(ctx).Err(); err == nil || time.Since(start) > time.Second {
		t.Fatalf("read took %s: %v", time.Since(start), err)
	}
	start = time.Now()
	err = client.Ping(context.Background()).Err()
	if elapsed := time.Since(start); err == nil || elapsed < timeout/2 || elapsed > timeout+time.Second {
		t.Fatalf("Redis read without caller deadline took %s: %v", elapsed, err)
	}
}
