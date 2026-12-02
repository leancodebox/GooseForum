package sharedcache

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/internal/redistest"
)

func TestAtomicUpdateSerializesCounters(t *testing.T) {
	c := New[int]("atomic-counter", 0)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if err := c.Update(t.Context(), "key", func(value int, found bool) (Change[int], error) {
				return SetTTL(value+1, time.Minute), nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	value, found, err := c.Get(t.Context(), "key")
	if err != nil || !found || value != 100 {
		t.Fatalf("counter=%d found=%v error=%v", value, found, err)
	}
}

func TestAtomicUpdateErrorPreservesExistingEntry(t *testing.T) {
	c := New[int]("atomic-error", 0)
	if err := c.Set(t.Context(), "key", 9, time.Minute); err != nil {
		t.Fatal(err)
	}
	rejected := errors.New("rejected")
	if err := c.Update(t.Context(), "key", func(value int, found bool) (Change[int], error) {
		return Keep[int](), rejected
	}); !errors.Is(err, rejected) {
		t.Fatalf("update error=%v", err)
	}
	value, found, err := c.Get(t.Context(), "key")
	if err != nil || !found || value != 9 {
		t.Fatalf("rejected update altered entry: value=%d found=%v error=%v", value, found, err)
	}
}

func TestUpdateDecisions(t *testing.T) {
	check := func(t *testing.T, c Cache[int], deadline func() int64) {
		ctx := t.Context()
		change := func(next Change[int]) error {
			return c.Update(ctx, "x", func(int, bool) (Change[int], error) { return next, nil })
		}
		if err := change(Replace(1)); !errors.Is(err, ErrNotFound) {
			t.Fatalf("replace missing: %v", err)
		}
		if err := change(SetTTL(1, 0)); !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("zero TTL: %v", err)
		}
		if err := change(SetTTL(1, time.Hour)); err != nil {
			t.Fatal(err)
		}
		var original int64
		if deadline != nil {
			original = deadline()
		}
		if err := change(Replace(2)); err != nil {
			t.Fatal(err)
		}
		if got, found, err := c.Get(ctx, "x"); err != nil || !found || got != 2 || (deadline != nil && deadline() != original) {
			t.Fatalf("replace: value=%d found=%v err=%v", got, found, err)
		}
		if err := change(SetTTL(3, 2*time.Hour)); err != nil || (deadline != nil && deadline() <= original) {
			t.Fatalf("refresh TTL: %v", err)
		}
		if err := change(Remove[int]()); err != nil {
			t.Fatal(err)
		}
		if _, found, err := c.Get(ctx, "x"); err != nil || found {
			t.Fatalf("remove: found=%v err=%v", found, err)
		}
	}
	t.Run("memory", func(t *testing.T) {
		c := New[int]("update-decisions", 0)
		check(t, c, nil)
	})
	t.Run("redis", func(t *testing.T) {
		_, options := redistest.Probe(t)
		c, _, _ := redisTestPair[int](t, options)
		b := c.redis
		check(t, c, func() int64 {
			ts, err := b.client.HPExpireTime(t.Context(), b.namespace, redisEntry+"x").Result()
			if err != nil {
				t.Fatal(err)
			}
			return ts[0]
		})
	})
}
