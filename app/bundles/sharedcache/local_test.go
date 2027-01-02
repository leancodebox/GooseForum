package sharedcache

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLoadErrorAndCachedNil(t *testing.T) {
	cache := NewLocal[any]("local-test", 1)
	failure := errors.New("load failed")
	if _, err := cache.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (any, error) {
		return nil, failure
	}); !errors.Is(err, failure) {
		t.Fatalf("load error = %v", err)
	}
	loads := 0
	for range 2 {
		value, err := cache.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (any, error) {
			loads++
			return nil, nil
		})
		if value != nil || err != nil {
			t.Fatalf("nil entry = %v, %v", value, err)
		}
	}
	if loads != 1 {
		t.Fatalf("loaded nil entry %d times", loads)
	}
	if _, found, err := cache.Take(t.Context(), "key"); !found || err != nil {
		t.Fatalf("take cached nil: found=%t err=%v", found, err)
	}
	if _, found, err := cache.Get(t.Context(), "key"); found || err != nil {
		t.Fatalf("after take: found=%t err=%v", found, err)
	}
}

func TestCapacityAndExpiration(t *testing.T) {
	cache := NewLocal[int]("bounded", 1)
	if err := cache.Set(t.Context(), "old", 1, time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := cache.Set(t.Context(), "new", 2, time.Nanosecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	for _, key := range []string{"old", "new"} {
		if _, found, err := cache.Get(t.Context(), key); found || err != nil {
			t.Fatalf("%s still present: found=%t err=%v", key, found, err)
		}
	}
}
