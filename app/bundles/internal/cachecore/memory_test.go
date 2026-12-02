package cachecore

import (
	"context"
	"errors"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

func TestMemoryIsolationAndInvalidation(t *testing.T) {
	a := newMemoryCache[int]("first", 3)
	b := newMemoryCache[int]("second", 3)
	a.Set(t.Context(), "user:1:audience:a", 1, time.Minute)
	a.Set(t.Context(), "user:1:audience:b", 2, time.Minute)
	a.Set(t.Context(), "user:10:audience:a", 10, time.Minute)
	b.Set(t.Context(), "user:1:audience:a", 20, time.Minute)
	if err := a.DeletePrefix(t.Context(), "user:1:audience:"); err != nil {
		t.Fatal(err)
	}
	load := func(context.Context) (int, error) { return 99, nil }
	for _, key := range []string{"user:1:audience:a", "user:1:audience:b"} {
		if got := testValue(a.GetOrLoad(t.Context(), key, time.Minute, load)); got != 99 {
			t.Fatalf("prefix invalidation retained %s: %d", key, got)
		}
	}
	if got := testValue(a.GetOrLoad(t.Context(), "user:10:audience:a", time.Minute, load)); got != 10 {
		t.Fatalf("prefix invalidation affected another user: %d", got)
	}
	a.Clear(t.Context())
	if got := testValue(b.GetOrLoad(t.Context(), "user:1:audience:a", time.Minute, load)); got != 20 {
		t.Fatalf("clear affected another namespace: %d", got)
	}
	if got := testValue(a.GetOrLoad(t.Context(), "user:10:audience:a", time.Minute, load)); got != 99 {
		t.Fatalf("clear retained entry: %d", got)
	}
}

func TestInvalidationDuringLoadPreventsReFill(t *testing.T) {
	for _, operation := range []string{"delete", "prefix", "clear", "set", "missing-update"} {
		t.Run(operation, func(t *testing.T) {
			c := newMemoryCache[int](operation, 0)
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				v, err := c.GetOrLoad(t.Context(), "user:1", time.Minute, func(context.Context) (int, error) {
					close(started)
					<-release
					return 1, nil
				})
				if !errors.Is(err, ErrLoadChanged) || v != 0 {
					t.Errorf("stale load returned %d, %v", v, err)
				}
			}()
			<-started
			want := 2
			switch operation {
			case "delete":
				c.Delete(t.Context(), "user:1")
			case "prefix":
				c.DeletePrefix(t.Context(), "user:")
			case "clear":
				c.Clear(t.Context())
			case "set":
				want = 3
				c.Set(t.Context(), "user:1", want, time.Minute)
			case "missing-update":
				if updateExisting(t.Context(), c, "user:1", func(v int) int { return v + 1 }, time.Minute) {
					t.Fatal("updated a missing entry")
				}
			}
			close(release)
			<-done
			if got := testValue(c.GetOrLoad(t.Context(), "user:1", time.Minute, func(context.Context) (int, error) { return 2, nil })); got != want {
				t.Fatalf("old load overwrote invalidation/write: %d, want %d", got, want)
			}
		})
	}
}

func TestConcurrentLoadsAndLoaderError(t *testing.T) {
	c := newMemoryCache[int]("concurrent", 0)
	var loads atomic.Int64
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			value, err := c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) {
				loads.Add(1)
				return 7, nil
			})
			if err != nil || value != 7 {
				t.Errorf("load = %d, %v", value, err)
			}
		})
	}
	wg.Wait()
	if loads.Load() != 1 {
		t.Fatalf("loader called %d times", loads.Load())
	}
	want := errors.New("loader failed")
	if _, err := c.GetOrLoad(t.Context(), "error", time.Minute, func(context.Context) (int, error) { return 0, want }); !errors.Is(err, want) {
		t.Fatalf("loader error = %v", err)
	}
	if got := testValue(c.GetOrLoad(t.Context(), "error", time.Minute, func(context.Context) (int, error) { return 8, nil })); got != 8 {
		t.Fatalf("loader failure was cached: %d", got)
	}
}

func TestNewRequestAfterInvalidationDoesNotJoinOldLoad(t *testing.T) {
	for _, operation := range []string{"delete", "prefix", "clear", "set", "missing-update"} {
		t.Run(operation, func(t *testing.T) {
			c := newMemoryCache[int]("flight-invalidation", 0)
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) {
					close(started)
					<-release
					return 1, nil
				}))
			}()
			<-started
			switch operation {
			case "delete":
				c.Delete(t.Context(), "key")
			case "prefix":
				c.DeletePrefix(t.Context(), "ke")
			case "clear":
				c.Clear(t.Context())
			case "set":
				c.Set(t.Context(), "key", 2, time.Minute)
			case "missing-update":
				if updateExisting(t.Context(), c, "key", func(v int) int { return v + 1 }, time.Minute) {
					t.Fatal("updated a missing entry")
				}
			}
			fresh := make(chan int, 1)
			go func() {
				fresh <- testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { return 2, nil }))
			}()
			select {
			case value := <-fresh:
				if value != 2 {
					t.Errorf("new request returned old value: %d", value)
				}
			case <-time.After(time.Second):
				t.Error("new request joined the invalidated load")
			}
			close(release)
			<-done
			if got := testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { return 3, nil })); got != 2 {
				t.Fatalf("old load replaced fresh cache entry: %d", got)
			}
		})
	}
}

func TestMemoryExpirationCapacityAndUpdate(t *testing.T) {
	c := newMemoryCache[int]("bounded", 2)
	for _, key := range []string{"a", "b", "c"} {
		c.Set(t.Context(), key, 1, time.Minute)
	}
	if got := testValue(c.GetOrLoad(t.Context(), "a", time.Minute, func(context.Context) (int, error) { return 9, nil })); got != 9 {
		t.Fatalf("capacity did not evict oldest entry: %d", got)
	}
	if updateExisting(t.Context(), c, "missing", func(v int) int { return v + 1 }, time.Minute) {
		t.Fatal("update created a missing entry")
	}
	if !updateExisting(t.Context(), c, "a", func(v int) int { return v + 1 }, 10*time.Millisecond) {
		t.Fatal("update failed for existing entry")
	}
	if got := testValue(c.GetOrLoad(t.Context(), "a", time.Minute, func(context.Context) (int, error) { return 0, nil })); got != 10 {
		t.Fatalf("updated value = %d", got)
	}
	time.Sleep(40 * time.Millisecond)
	if got := testValue(c.GetOrLoad(t.Context(), "a", time.Minute, func(context.Context) (int, error) { return 11, nil })); got != 11 {
		t.Fatalf("expired entry did not reload: %d", got)
	}
}

func TestLocalCacheUsesDefaultCapacity(t *testing.T) {
	c := newMemoryCache[int]("default-capacity", 0)
	capacity := int(cacheconfig.Current().DefaultLocal)
	for i := range capacity + 1 {
		if err := c.Set(t.Context(), strconv.Itoa(i), i, time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if _, found, err := c.Get(t.Context(), "0"); found || err != nil {
		t.Fatalf("oldest entry after reaching default capacity: found=%t err=%v", found, err)
	}
	if got, found, err := c.Get(t.Context(), strconv.Itoa(capacity)); got != capacity || !found || err != nil {
		t.Fatalf("newest entry after reaching default capacity = (%d, %t, %v)", got, found, err)
	}
}

// Wait for callers to attach to an active flight without timing the loader.
func waitFlightUsers(t *testing.T, c Cache[int], key string, users int) {
	t.Helper()
	backend, _ := c.(*cache[int]).resolve()
	memory := backend.(*memoryBackend[int])
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		memory.mu.Lock()
		pending := memory.flights[key]
		found := pending != nil && pending.users == users
		memory.mu.Unlock()
		if found {
			return
		}
		runtime.Gosched()
	}
	t.Fatalf("flight %q did not reach %d callers", key, users)
}

func TestUnrelatedMutationPreservesFlightAndFill(t *testing.T) {
	for _, operation := range []string{"set", "delete", "prefix", "update", "missing-update"} {
		t.Run(operation, func(t *testing.T) {
			c := newMemoryCache[int]("unrelated", 0)
			backend, _ := c.(*cache[int]).resolve()
			memory := backend.(*memoryBackend[int])
			c.Set(t.Context(), "other", 1, time.Minute)
			started, release := make(chan struct{}), make(chan struct{})
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			t.Cleanup(unblock)
			var loads atomic.Int64
			load := func(context.Context) (int, error) {
				if loads.Add(1) == 1 {
					close(started)
				}
				<-release
				return 7, nil
			}
			results := make(chan int, 2)
			go func() {
				results <- testValue(c.GetOrLoad(t.Context(), "target", time.Minute, load))
			}()
			<-started
			memory.mu.Lock()
			originalFlight := memory.flights["target"]
			memory.mu.Unlock()
			switch operation {
			case "set":
				c.Set(t.Context(), "other", 2, time.Minute)
			case "delete":
				c.Delete(t.Context(), "other")
			case "prefix":
				c.DeletePrefix(t.Context(), "other")
			case "update":
				updateExisting(t.Context(), c, "other", func(v int) int { return v + 1 }, time.Minute)
			case "missing-update":
				if updateExisting(t.Context(), c, "missing", func(v int) int { return v + 1 }, time.Minute) {
					t.Fatal("updated a missing entry")
				}
			}
			memory.mu.Lock()
			unchanged := memory.flights["target"] == originalFlight
			memory.mu.Unlock()
			if !unchanged {
				t.Fatal("unrelated mutation detached active flight")
			}
			go func() {
				results <- testValue(c.GetOrLoad(t.Context(), "target", time.Minute, load))
			}()
			waitFlightUsers(t, c, "target", 2)
			unblock()
			for range 2 {
				if value := <-results; value != 7 {
					t.Fatalf("load returned %d", value)
				}
			}
			if value := testValue(c.GetOrLoad(t.Context(), "target", time.Minute, load)); value != 7 || loads.Load() != 1 {
				t.Fatalf("flight/fill lost: value=%d, loads=%d", value, loads.Load())
			}
			memory.mu.Lock()
			remaining := len(memory.flights)
			memory.mu.Unlock()
			if remaining != 0 {
				t.Fatalf("retained %d completed flight records", remaining)
			}
		})
	}
}

func TestOldCompletionPreservesReplacementFlight(t *testing.T) {
	c := newMemoryCache[int]("replacement", 0)
	oldStarted, oldRelease, oldDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	newStarted, newRelease := make(chan struct{}), make(chan struct{})
	var oldOnce, newOnce sync.Once
	unblockOld := func() { oldOnce.Do(func() { close(oldRelease) }) }
	unblockNew := func() { newOnce.Do(func() { close(newRelease) }) }
	t.Cleanup(unblockOld)
	t.Cleanup(unblockNew)
	go func() {
		defer close(oldDone)
		testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) {
			close(oldStarted)
			<-oldRelease
			return 1, nil
		}))
	}()
	<-oldStarted
	c.Delete(t.Context(), "key")
	var loads atomic.Int64
	load := func(context.Context) (int, error) {
		if loads.Add(1) == 1 {
			close(newStarted)
		}
		<-newRelease
		return 2, nil
	}
	results := make(chan int, 2)
	go func() {
		results <- testValue(c.GetOrLoad(t.Context(), "key", time.Minute, load))
	}()
	<-newStarted
	unblockOld()
	<-oldDone
	go func() {
		results <- testValue(c.GetOrLoad(t.Context(), "key", time.Minute, load))
	}()
	waitFlightUsers(t, c, "key", 2)
	unblockNew()
	for range 2 {
		if value := <-results; value != 2 {
			t.Fatalf("replacement returned %d", value)
		}
	}
	if value := testValue(c.GetOrLoad(t.Context(), "key", time.Minute, load)); value != 2 || loads.Load() != 1 {
		t.Fatalf("replacement flight lost: value=%d, loads=%d", value, loads.Load())
	}
}

func TestNilInterfaceValueCanBeCached(t *testing.T) {
	c := newMemoryCache[any]("nil-value", 0)
	loads := 0
	for range 2 {
		value, err := c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (any, error) { loads++; return nil, nil })
		if value != nil || err != nil {
			t.Fatalf("nil load = %v, %v", value, err)
		}
	}
	if loads != 1 {
		t.Fatalf("nil value loaded %d times", loads)
	}
}

func TestDifferentKeysLoadConcurrently(t *testing.T) {
	c := newMemoryCache[int]("different-keys", 0)
	started, release, done := make(chan string, 2), make(chan struct{}), make(chan struct{}, 2)
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	for _, key := range []string{"a", "b"} {
		go func() {
			defer func() { done <- struct{}{} }()
			testValue(c.GetOrLoad(t.Context(), key, time.Minute, func(context.Context) (int, error) {
				started <- key
				<-release
				return 1, nil
			}))
		}()
	}
	for range 2 {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("one key's loader blocked another key")
		}
	}
	unblock()
	for range 2 {
		<-done
	}
}

func TestLoaderPanicDoesNotPoisonFlight(t *testing.T) {
	c := newMemoryCache[int]("panic-retry", 0)
	backend, _ := c.(*cache[int]).resolve()
	memory := backend.(*memoryBackend[int])
	func() {
		defer func() {
			if recover() == nil {
				t.Error("loader panic was not propagated")
			}
		}()
		testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { panic("loader panic") }))
	}()
	memory.mu.Lock()
	remaining := len(memory.flights)
	memory.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("panic retained %d flight records", remaining)
	}
	if got := testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { return 8, nil })); got != 8 {
		t.Fatalf("load after panic returned %d", got)
	}
}

func TestConcurrentReadsAndInvalidationsConverge(t *testing.T) {
	const keyCount = 64
	c := newMemoryCache[uint64]("invalidation-stress", keyCount)
	backend, _ := c.(*cache[uint64]).resolve()
	memory := backend.(*memoryBackend[uint64])
	var source [keyCount]atomic.Uint64
	keys := make([]string, keyCount)
	for i := range keys {
		keys[i] = "user:" + strconv.Itoa(i) + ":profile"
		source[i].Store(1)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	for worker := range 32 {
		wg.Go(func() {
			<-start
			for round := range 500 {
				i := (round + worker) % keyCount
				value, err := c.GetOrLoad(t.Context(), keys[i], time.Minute, func(context.Context) (uint64, error) {
					value := source[i].Load()
					// Allow invalidation to interleave after the source was read.
					runtime.Gosched()
					return value, nil
				})
				if errors.Is(err, ErrLoadChanged) {
					continue
				}
				if err != nil || value == 0 {
					t.Errorf("concurrent read = %d, %v", value, err)
					return
				}
			}
		})
	}
	wg.Go(func() {
		<-start
		for round := range 1000 {
			i := round % keyCount
			source[i].Add(1)
			var err error
			switch round % 3 {
			case 0:
				err = c.Delete(t.Context(), keys[i])
			case 1:
				err = c.DeletePrefix(t.Context(), "user:"+strconv.Itoa(i)+":")
			case 2:
				err = c.Clear(t.Context())
			}
			if err != nil {
				t.Error(err)
				return
			}
		}
	})
	close(start)
	wg.Wait()
	for i, key := range keys {
		value, err := c.GetOrLoad(t.Context(), key, time.Minute, func(context.Context) (uint64, error) { return source[i].Load(), nil })
		if err != nil || value != source[i].Load() {
			t.Fatalf("stale refill after writes settled for %q: got %d, want %d, err %v", key, value, source[i].Load(), err)
		}
	}
	memory.mu.Lock()
	remaining := len(memory.flights)
	memory.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("stress run retained %d flight records", remaining)
	}
}

func TestTakeAcrossClients(t *testing.T) {
	backend := &memoryBackend[int]{}
	first := withBackend(backend)
	second := withBackend(backend)
	if err := first.Set(t.Context(), "ticket", 42, time.Minute); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var successes atomic.Int32
	for i := range 32 {
		client := first
		if i%2 == 0 {
			client = second
		}
		wg.Go(func() {
			value, found, err := client.Take(t.Context(), "ticket")
			if err != nil {
				t.Error(err)
				return
			}
			if found {
				if value != 42 {
					t.Errorf("unexpected value: %d", value)
				}
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("took ticket %d times", successes.Load())
	}
	if err := first.Set(t.Context(), "expired", 1, time.Nanosecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	if _, found, err := second.Take(t.Context(), "expired"); err != nil || found {
		t.Fatalf("expired entry: found=%t, err=%v", found, err)
	}
}

// testValue is for value-only assertions; other tests check operation errors.
func testValue[V any](value V, err error) V { return value }
func updateExisting[V any](ctx context.Context, c Cache[V], key string, fn func(V) V, ttl time.Duration) bool {
	var found bool
	err := c.Update(ctx, key, func(v V, exists bool) (Change[V], error) {
		found = exists
		if !exists {
			return Keep[V](), nil
		}
		return SetTTL(fn(v), ttl), nil
	})
	return found && err == nil
}

func withBackend[V any](b Backend[V]) *cache[V] {
	return &cache[V]{resolve: func() (Backend[V], error) { return b, nil }}
}

func newMemoryCache[V any](name string, size uint64) Cache[V] {
	b := NewMemory[V](size)
	return New(name, b)
}

func TestReplaceKeepsMemoryDeadline(t *testing.T) {
	b := &memoryBackend[int]{}
	c := withBackend(b)
	if err := c.Set(t.Context(), "x", 1, time.Hour); err != nil {
		t.Fatal(err)
	}
	deadline := b.cache.Get("x").ExpiresAt()
	if err := c.Update(t.Context(), "x", func(int, bool) (Change[int], error) { return Replace(2), nil }); err != nil {
		t.Fatal(err)
	}
	if !deadline.Equal(b.cache.Get("x").ExpiresAt()) {
		t.Fatal("replace changed expiration")
	}
	if err := c.Update(t.Context(), "x", func(int, bool) (Change[int], error) { return SetTTL(3, 2*time.Hour), nil }); err != nil {
		t.Fatal(err)
	}
	if !b.cache.Get("x").ExpiresAt().After(deadline) {
		t.Fatal("setting a new TTL did not extend expiration")
	}
}
