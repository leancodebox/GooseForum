package sharedcache

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func useRedisState(t *testing.T) *redisBackend[[]byte] {
	t.Helper()
	_, options := redistest.Probe(t)
	client := redis.NewClient(options)
	original := selection
	backend := newRedisBackend[[]byte](client, "test-"+uuid.NewString(), stateNamespace)
	selection = &backendSelection{state: redisStateStore{backend}}
	selection.configured.Store(true)
	t.Cleanup(func() {
		selection = original
		if err := backend.Clear(context.Background()); err != nil {
			t.Error(err)
		}
		_ = client.Close()
	})
	return backend
}

func TestRedisStateBatchAndAtomicUpdates(t *testing.T) {
	backend := useRedisState(t)
	if err := NewState().Update(t.Context(), "saved", func([]byte, bool) (Change[[]byte], error) {
		return SetTTL([]byte("saved"), time.Hour), nil
	}); err != nil {
		t.Fatal(err)
	}
	const workers = 5
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range 8 {
				if err := NewState().Update(t.Context(), "count", func(current []byte, exists bool) (Change[[]byte], error) {
					if !exists {
						return SetTTL([]byte{1}, time.Minute), nil
					}
					return SetTTL([]byte{current[0] + 1}, time.Minute), nil
				}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	values, err := NewState().ReadMany(t.Context(), []string{"count", "saved", "missing", "count"})
	if err != nil || len(values) != 2 || !bytes.Equal(values["count"], []byte{workers * 8}) || string(values["saved"]) != "saved" {
		t.Fatalf("ReadState = %v, %v", values, err)
	}
	before, err := backend.client.HPExpireTime(t.Context(), backend.namespace, redisEntry+"count", redisEntry+"saved").Result()
	if err != nil || len(before) != 2 || before[0] <= 0 || before[1] <= 0 {
		t.Fatalf("deadlines = %v, %v", before, err)
	}
	if err := NewState().Update(t.Context(), "count", func(current []byte, _ bool) (Change[[]byte], error) {
		current[0] = 0
		return Keep[[]byte](), nil
	}); err != nil {
		t.Fatal(err)
	}
	rejected := errors.New("quota rejected")
	if err := NewState().Update(t.Context(), "count", func([]byte, bool) (Change[[]byte], error) {
		return SetTTL([]byte{0}, time.Hour), rejected
	}); !errors.Is(err, rejected) {
		t.Fatalf("UpdateState = %v, want callback error", err)
	}
	after, err := backend.client.HPExpireTime(t.Context(), backend.namespace, redisEntry+"count").Result()
	if err != nil || len(after) != 1 || after[0] != before[0] {
		t.Fatalf("deadline changed: before=%v after=%v err=%v", before, after, err)
	}
	values, err = NewState().ReadMany(t.Context(), []string{"count"})
	if err != nil || !bytes.Equal(values["count"], []byte{workers * 8}) {
		t.Fatalf("value changed during keep or rejected update: %v, %v", values, err)
	}
}
