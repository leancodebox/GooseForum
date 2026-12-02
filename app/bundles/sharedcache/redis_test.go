package sharedcache

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func redisTestPair[V any](t *testing.T, options *redis.Options) (*Cache[V], *Cache[V], *redisBackend[V]) {
	t.Helper()
	first, second := redis.NewClient(options), redis.NewClient(options)
	prefix := "test-" + uuid.NewString()
	a := newRedisBackend[V](first, prefix, "shared")
	b := newRedisBackend[V](second, prefix, "shared")
	other := newRedisBackend[V](second, prefix, "other")
	t.Cleanup(func() {
		ctx, cancel := redisContext()
		defer cancel()
		if err := second.Del(ctx, a.namespace, other.namespace).Err(); err != nil {
			t.Error(err)
		}
		_ = first.Close()
		_ = second.Close()
	})
	return NewWithBackend("shared", a), NewWithBackend("shared", b), other
}

func TestRedisConfiguration(t *testing.T) {
	url, _ := redistest.Probe(t)
	originalSelection := selection
	selection = &backendSelection{driver: "memory"}
	t.Cleanup(func() { selection = originalSelection })
	prefix := "test-" + uuid.NewString()
	for key, value := range map[string]string{
		"cache.driver": "redis", "cache.redis.url": "invalid-url", "cache.redis.prefix": prefix,
	} {
		old := preferences.GetString(key)
		preferences.Set(key, value)
		t.Cleanup(func() { preferences.Set(key, old) })
	}
	if err := ConfigureFromPreferences(); err == nil {
		t.Fatal("Redis startup accepted an invalid URL")
	}
	preferences.Set("cache.redis.url", url)
	if err := ConfigureFromPreferences(); err != nil {
		t.Fatal(err)
	}
	client := selection.redis
	t.Cleanup(func() {
		ctx, cancel := redisContext()
		defer cancel()
		_ = client.Del(ctx, newRedisBackend[int](client, prefix, "config").namespace).Err()
		_ = client.Close()
	})
	a, b := &Cache[int]{Name: "config"}, &Cache[int]{Name: "config"}
	if err := a.Set("key", 42, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, found, err := b.Get("key"); err != nil || !found || got != 42 {
		t.Fatalf("shared cache configured via preferences = (%d, %v, %v)", got, found, err)
	}
	local, otherLocal := NewLocal[int]("config", 1), NewLocal[int]("config", 1)
	if _, found, err := local.Get("key"); found || err != nil {
		t.Fatalf("local cache read Redis entry: found=%t err=%v", found, err)
	}
	if err := local.Set("key", 7, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, found, err := otherLocal.Get("key"); found || err != nil {
		t.Fatalf("separate local cache read the entry: found=%t err=%v", found, err)
	}
	if err := local.Clear(); err != nil {
		t.Fatal(err)
	}
	if got, found, err := b.Get("key"); err != nil || !found || got != 42 {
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
		if err := a.Set(key, want, ttl); err != nil {
			t.Fatal(err)
		}
	}
	if err := other.Set("other-user", want, time.Minute); err != nil {
		t.Fatal(err)
	}
	got, err := b.GetOrLoadE("user[*]:a", func() (value, error) {
		return value{}, errors.New("cache hit unexpectedly reloaded")
	}, time.Minute)
	if err != nil || got.Rendered != want.Rendered || !got.Created.Equal(want.Created) || got.Solved == nil || *got.Solved {
		t.Fatalf("Redis hit = (%+v, %v)", got, err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		_, found, err := b.Get("expires")
		if err != nil || (found && time.Now().After(deadline)) {
			t.Fatalf("entry did not expire: found=%v, err=%v", found, err)
		}
		if !found {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := b.DeletePrefix("user[*]:"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := a.Get("user[*]:a"); err != nil || found {
		t.Fatalf("literal prefix still visible: found=%v, err=%v", found, err)
	}
	if _, found, err := a.Get("other-user"); err != nil || !found {
		t.Fatalf("prefix affected another entry: found=%v, err=%v", found, err)
	}
	if err := a.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, found, err := b.Get("other-user"); err != nil || found {
		t.Fatalf("clear retained matching namespace: found=%v, err=%v", found, err)
	}
	if _, found, err := other.Get("other-user"); err != nil || !found {
		t.Fatalf("clear affected another namespace: found=%v, err=%v", found, err)
	}
}

func TestRedisInvalidationFencesLoadsAcrossClients(t *testing.T) {
	_, options := redistest.Probe(t)
	for _, operation := range []string{"delete", "prefix", "clear", "missing-update", "unrelated-prefix"} {
		t.Run(operation, func(t *testing.T) {
			a, b, _ := redisTestPair[int](t, options)
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release); <-done })
			defer unblock()
			go func() {
				defer close(done)
				_, err := a.GetOrLoadE("user:1", func() (int, error) {
					close(started)
					<-release
					return 1, nil
				}, time.Minute)
				if err != nil {
					t.Error(err)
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
				err = b.Delete("user:1")
			case "prefix":
				err = b.DeletePrefix("user:")
			case "clear":
				err = b.Clear()
			case "missing-update":
				if b.UpdateIfPresent("user:1", func(v int) int { return v + 1 }, time.Minute) {
					t.Fatal("conditional update created an entry")
				}
			case "unrelated-prefix":
				err = b.DeletePrefix("user:2")
			}
			if err != nil {
				t.Fatal(err)
			}
			if operation == "unrelated-prefix" {
				unblock()
				if got, found, err := b.Get("user:1"); err != nil || !found || got != 1 {
					t.Fatalf("unrelated invalidation interrupted fill: (%d, %v, %v)", got, found, err)
				}
				return
			}
			// Leave the key missing so a stale fill cannot hide behind a newer value.
			loadErr := errors.New("fresh load ran")
			fresh := make(chan error, 1)
			go func() {
				_, err := a.GetOrLoadE("user:1", func() (int, error) { return 0, loadErr }, time.Minute)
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
			if _, found, err := b.Get("user:1"); err != nil || found {
				t.Fatalf("old load repopulated an invalidated key: found=%v, err=%v", found, err)
			}
		})
	}
}

func TestRedisTakeAndAtomicUpdateAcrossClients(t *testing.T) {
	_, options := redistest.Probe(t)
	a, b, _ := redisTestPair[int](t, options)
	if err := a.Set("ticket", 42, time.Minute); err != nil {
		t.Fatal(err)
	}
	var successfulTakes atomic.Int32
	var wg sync.WaitGroup
	for _, cache := range []*Cache[int]{a, b} {
		wg.Go(func() {
			got, ok, err := cache.Take("ticket")
			if err != nil || (ok && got != 42) {
				t.Errorf("Take = (%d, %v, %v)", got, ok, err)
			}
			if ok {
				successfulTakes.Add(1)
			}
		})
		wg.Go(func() {
			for range 20 {
				if err := cache.AtomicUpdate("attempts", func(current int, _ bool) (int, time.Duration, error) {
					return current + 1, time.Minute, nil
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
	if got, found, err := a.Get("attempts"); err != nil || !found || got != 40 {
		t.Fatalf("atomic counter = (%d, %v, %v)", got, found, err)
	}

	updating, release := make(chan struct{}), make(chan struct{})
	var updated bool
	wg.Go(func() {
		updated = a.UpdateIfPresent("attempts", func(current int) int {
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
	err := b.Delete("attempts")
	close(release)
	wg.Wait()
	if err != nil || updated {
		t.Fatalf("delete error = %v, update succeeded = %v", err, updated)
	}
	if _, found, err := b.Get("attempts"); err != nil || found {
		t.Fatalf("conditional update recreated a deleted value: found=%v, err=%v", found, err)
	}
}

func TestRedisReadFailureUsesLoader(t *testing.T) {
	_, options := redistest.Probe(t)
	a, _, _ := redisTestPair[int](t, options)
	if err := a.backend.(*redisBackend[int]).client.Close(); err != nil {
		t.Fatal(err)
	}
	if value, err := a.GetOrLoadE("key", func() (int, error) { return 42, nil }, time.Minute); value != 42 || err != nil {
		t.Fatalf("loader fallback = (%d, %v)", value, err)
	}
	if _, found, err := a.Take("key"); found || err == nil {
		t.Fatalf("Take on unavailable Redis = (found=%v, err=%v)", found, err)
	}
}
