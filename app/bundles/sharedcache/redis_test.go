package sharedcache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func redisTestPair[V any](t *testing.T, options *redis.Options) (*testRedisCache[V], *testRedisCache[V], *redisBackend[V]) {
	t.Helper()
	first, second := redis.NewClient(options), redis.NewClient(options)
	prefix := "test-" + uuid.NewString()
	a := newRedisBackend[V](first, prefix, "shared")
	b := newRedisBackend[V](second, prefix, "shared")
	other := newRedisBackend[V](second, prefix, "other")
	t.Cleanup(func() {
		ctx, cancel := redisContext(context.Background())
		defer cancel()
		if err := second.Del(ctx, a.namespace, other.namespace).Err(); err != nil {
			t.Error(err)
		}
		_ = first.Close()
		_ = second.Close()
	})
	return withBackend(a), withBackend(b), other
}

func TestRedisConfiguration(t *testing.T) {
	url, _ := redistest.Probe(t)
	if runInFreshProcess(t) {
		return
	}
	originalSelection := selection
	selection = &backendSelection{}
	t.Cleanup(func() { selection = originalSelection })
	prefix := "test-" + uuid.NewString()
	for key, value := range map[string]string{
		"cache.driver": "redis", "cache.redis.url": "invalid-url", "cache.redis.prefix": prefix,
	} {
		old := preferences.GetString(key)
		preferences.Set(key, value)
		t.Cleanup(func() { preferences.Set(key, old) })
	}
	a, b := New[int]("config", 0), New[int]("config", 0)
	if _, _, err := a.Get(t.Context(), "key"); err == nil {
		t.Fatal("first use before Redis setup silently selected memory")
	}
	if err := ConfigureFromPreferences(); err == nil {
		t.Fatal("Redis startup accepted an invalid URL")
	}
	preferences.Set("cache.redis.url", url)
	if err := ConfigureFromPreferences(); err != nil {
		t.Fatal(err)
	}
	client := selection.redis
	conn, err := redisconnect.Connect(t.Context())
	if err != nil || conn.Client != client {
		t.Fatal("cache did not use process Redis client", err)
	}
	t.Cleanup(func() {
		ctx, cancel := redisContext(context.Background())
		defer cancel()
		_ = client.Del(ctx, newRedisBackend[int](client, prefix, "config").namespace).Err()
	})
	if err := a.Set(t.Context(), "key", 42, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, found, err := b.Get(t.Context(), "key"); err != nil || !found || got != 42 {
		t.Fatalf("shared cache configured via preferences = (%d, %v, %v)", got, found, err)
	}
	local, otherLocal := NewLocal[int]("config", 1), NewLocal[int]("config", 1)
	if _, found, err := local.Get(t.Context(), "key"); found || err != nil {
		t.Fatalf("local cache read Redis entry: found=%t err=%v", found, err)
	}
	if err := local.Set(t.Context(), "key", 7, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, found, err := otherLocal.Get(t.Context(), "key"); found || err != nil {
		t.Fatalf("separate local cache read the entry: found=%t err=%v", found, err)
	}
	if err := local.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, found, err := b.Get(t.Context(), "key"); err != nil || !found || got != 42 {
		t.Fatalf("local cache changed the Redis entry: (%d, %v, %v)", got, found, err)
	}
}

func TestRedisSharesTTLAndInvalidation(t *testing.T) {
	type value struct {
		Rendered string `json:"-"`
		Created  time.Time
		Solved   *bool
	}
	_, options := redistest.Probe(t)
	a, b, other := redisTestPair[value](t, options)
	unsolved := false
	want := value{Rendered: "<p>rendered</p>", Created: time.Now(), Solved: &unsolved}
	for key, ttl := range map[string]time.Duration{"user[*]:a": time.Minute, "other-user": time.Minute, "expires": 30 * time.Millisecond} {
		if err := a.Set(t.Context(), key, want, ttl); err != nil {
			t.Fatal(err)
		}
	}
	if err := other.Set(t.Context(), "other-user", want, time.Minute); err != nil {
		t.Fatal(err)
	}
	got, err := b.GetOrLoad(t.Context(), "user[*]:a", time.Minute, func(context.Context) (value, error) {
		return value{}, errors.New("cache hit unexpectedly reloaded")
	})
	if err != nil || got.Rendered != want.Rendered || !got.Created.Equal(want.Created) || got.Solved == nil || *got.Solved {
		t.Fatalf("Redis hit = (%+v, %v)", got, err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		_, found, err := b.Get(t.Context(), "expires")
		if err != nil || (found && time.Now().After(deadline)) {
			t.Fatalf("entry did not expire: found=%v, err=%v", found, err)
		}
		if !found {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := b.Delete(t.Context(), "user[*]:a"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := a.Get(t.Context(), "user[*]:a"); err != nil || found {
		t.Fatalf("literal prefix still visible: found=%v, err=%v", found, err)
	}
	if _, found, err := a.Get(t.Context(), "other-user"); err != nil || !found {
		t.Fatalf("prefix affected another entry: found=%v, err=%v", found, err)
	}
	if err := a.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, found, err := b.Get(t.Context(), "other-user"); err != nil || found {
		t.Fatalf("clear retained matching namespace: found=%v, err=%v", found, err)
	}
	if _, found, err := other.Get(t.Context(), "other-user"); err != nil || !found {
		t.Fatalf("clear affected another namespace: found=%v, err=%v", found, err)
	}
}

func TestRedisInvalidationFencesLoadsAcrossClients(t *testing.T) {
	_, options := redistest.Probe(t)
	for _, operation := range []string{"delete", "clear", "missing-update", "unrelated-key"} {
		t.Run(operation, func(t *testing.T) {
			a, b, _ := redisTestPair[int](t, options)
			a.redis.policy, b.redis.policy = fenced, fenced
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release); <-done })
			defer unblock()
			go func() {
				defer close(done)
				_, err := a.GetOrLoad(t.Context(), "user:1", time.Minute, func(context.Context) (int, error) {
					close(started)
					<-release
					return 1, nil
				})
				if (operation == "unrelated-key" && err != nil) || (operation != "unrelated-key" && !errors.Is(err, errLoadChanged)) {
					t.Errorf("unexpected load outcome: %v", err)
				}
			}()
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("loader did not start")
			}
			var err error
			switch operation {
			case "delete":
				err = b.Delete(t.Context(), "user:1")
			case "clear":
				err = b.Clear(t.Context())
			case "missing-update":
				if updateExisting(t.Context(), b, "user:1", func(v int) int { return v + 1 }, time.Minute) {
					t.Fatal("conditional update created an entry")
				}
			case "unrelated-key":
				err = b.Delete(t.Context(), "user:2")
			}
			if err != nil {
				t.Fatal(err)
			}
			if operation == "unrelated-key" {
				unblock()
				if got, found, err := b.Get(t.Context(), "user:1"); err != nil || !found || got != 1 {
					t.Fatalf("unrelated invalidation interrupted fill: (%d, %v, %v)", got, found, err)
				}
				return
			}
			// Leave the key missing so a stale fill cannot hide behind a newer value.
			loadErr := errors.New("fresh load ran")
			fresh := make(chan error, 1)
			go func() {
				_, err := a.GetOrLoad(t.Context(), "user:1", time.Minute, func(context.Context) (int, error) { return 0, loadErr })
				fresh <- err
			}()
			select {
			case err := <-fresh:
				if !errors.Is(err, loadErr) {
					t.Fatalf("fresh load error = %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("request after invalidation joined the old load")
			}
			unblock()
			if _, found, err := b.Get(t.Context(), "user:1"); err != nil || found {
				t.Fatalf("old load repopulated an invalidated key: found=%v, err=%v", found, err)
			}
		})
	}
}

func TestRedisTakeAndAtomicUpdateAcrossClients(t *testing.T) {
	_, options := redistest.Probe(t)
	a, b, _ := redisTestPair[int](t, options)
	if err := a.Set(t.Context(), "ticket", 42, time.Minute); err != nil {
		t.Fatal(err)
	}
	var successfulTakes atomic.Int32
	var wg sync.WaitGroup
	for _, cache := range []Cache[int]{a, b} {
		wg.Go(func() {
			got, ok, err := cache.Take(t.Context(), "ticket")
			if err != nil || (ok && got != 42) {
				t.Errorf("Take = (%d, %v, %v)", got, ok, err)
			}
			if ok {
				successfulTakes.Add(1)
			}
		})
		wg.Go(func() {
			for range 20 {
				if err := cache.Update(t.Context(), "attempts", func(current int, _ bool) (Change[int], error) {
					return SetTTL(current+1, time.Minute), nil
				}); err != nil {
					t.Error(err)
					break
				}
			}
		})
	}
	wg.Wait()
	if successfulTakes.Load() != 1 {
		t.Fatalf("ticket redeemed %d times", successfulTakes.Load())
	}
	if got, found, err := a.Get(t.Context(), "attempts"); err != nil || !found || got != 40 {
		t.Fatalf("atomic counter = (%d, %v, %v)", got, found, err)
	}

	updating, release := make(chan struct{}), make(chan struct{})
	var updated bool
	wg.Go(func() {
		updated = updateExisting(t.Context(), a, "attempts", func(current int) int {
			close(updating)
			<-release
			return current + 1
		}, time.Minute)
	})
	select {
	case <-updating:
	case <-time.After(3 * time.Second):
		close(release)
		wg.Wait()
		t.Fatal("conditional update did not start")
	}
	err := b.Delete(t.Context(), "attempts")
	close(release)
	wg.Wait()
	if err != nil || updated {
		t.Fatalf("delete error = %v, update succeeded = %v", err, updated)
	}
	if _, found, err := b.Get(t.Context(), "attempts"); err != nil || found {
		t.Fatalf("conditional update recreated a deleted value: found=%v, err=%v", found, err)
	}
}

func TestRedisReadFailureReturnsError(t *testing.T) {
	_, options := redistest.Probe(t)
	a, _, _ := redisTestPair[int](t, options)
	if err := a.redis.client.Close(); err != nil {
		t.Fatal(err)
	}
	if value, err := a.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { t.Fatal("loader ran after Redis error"); return 42, nil }); value != 0 || err == nil {
		t.Fatalf("loader fallback = (%d, %v)", value, err)
	}
	if _, found, err := a.Take(t.Context(), "key"); found || err == nil {
		t.Fatalf("Take on unavailable Redis = (found=%v, err=%v)", found, err)
	}
}

type testRedisCache[V any] struct {
	Cache[V]
	redis *redisBackend[V]
}

func withBackend[V any](b *redisBackend[V]) *testRedisCache[V] {
	return &testRedisCache[V]{bindTestBackend[V](b), b}
}

func TestRedisRejectedMissLeavesNoMarker(t *testing.T) {
	_, opts := redistest.Probe(t)
	a, _, _ := redisTestPair[int](t, opts)
	rejected := errors.New("missing")
	for _, key := range []string{"a", "b", "c"} {
		if err := a.Update(t.Context(), key, func(int, bool) (Change[int], error) { return Keep[int](), rejected }); !errors.Is(err, rejected) {
			t.Fatal(err)
		}
	}
	if n, e := a.redis.client.HLen(t.Context(), a.redis.namespace).Result(); e != nil || n != 0 {
		t.Fatalf("fields=%d err=%v", n, e)
	}
}

func TestRedisRejectedUpdateDoesNotCancelNewLoader(t *testing.T) {
	_, opts := redistest.Probe(t)
	a, b, _ := redisTestPair[int](t, opts)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	rejected := errors.New("not found")
	err := a.Update(t.Context(), "k", func(int, bool) (Change[int], error) {
		go func() {
			_, err := b.GetOrLoad(t.Context(), "k", time.Minute, func(context.Context) (int, error) { close(started); <-release; return 2, nil })
			done <- err
		}()
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("loader did not start")
		}
		return Keep[int](), rejected
	})
	close(release)
	if e := <-done; e != nil || !errors.Is(err, rejected) {
		t.Fatal(e, err)
	}
	if v, ok, e := a.Get(t.Context(), "k"); e != nil || !ok || v != 2 {
		t.Fatal(v, ok, e)
	}
}
