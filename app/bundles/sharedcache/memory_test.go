package sharedcache

import (
	"context"
	"errors"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

func TestMemoryIsolationAndInvalidation(t *testing.T) {
	a := NewGrouped[int]("memory-isolation", 3)
	b := memoryForTest[int](3)
	a.Set(t.Context(), "1:audience:a", 1, time.Minute)
	a.Set(t.Context(), "1:audience:b", 2, time.Minute)
	a.Set(t.Context(), "10:audience:a", 10, time.Minute)
	b.Set(t.Context(), "1:audience:a", 20, time.Minute)
	if err := a.DeleteGroup(t.Context(), "1:"); err != nil {
		t.Fatal(err)
	}
	load := func(context.Context) (int, error) { return 99, nil }
	for _, key := range []string{"1:audience:a", "1:audience:b"} {
		if got := testValue(a.GetOrLoad(t.Context(), key, time.Minute, load)); got != 99 {
			t.Fatalf("prefix invalidation retained %s: %d", key, got)
		}
	}
	if got := testValue(a.GetOrLoad(t.Context(), "10:audience:a", time.Minute, load)); got != 10 {
		t.Fatalf("prefix invalidation affected another user: %d", got)
	}
	a.DeleteGroup(t.Context(), "10:")
	if got := testValue(b.GetOrLoad(t.Context(), "1:audience:a", time.Minute, load)); got != 20 {
		t.Fatalf("clear affected another namespace: %d", got)
	}
	if got := testValue(a.GetOrLoad(t.Context(), "10:audience:a", time.Minute, load)); got != 99 {
		t.Fatalf("clear retained entry: %d", got)
	}
}

func TestFencedInvalidationDuringLoadPreventsRefill(t *testing.T) {
	for _, operation := range []string{"delete", "clear", "set", "missing-update"} {
		t.Run(operation, func(t *testing.T) {
			c := bindTestBackend(&memoryBackend[int]{fenced: true})
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				v, err := c.GetOrLoad(t.Context(), "user:1", time.Minute, func(context.Context) (int, error) {
					close(started)
					<-release
					return 1, nil
				})
				if operation == "set" && err == nil && v == 3 {
					return
				}
				if !errors.Is(err, errLoadChanged) || v != 0 {
					t.Errorf("stale load returned %d, %v", v, err)
				}
			}()
			<-started
			want := 2
			switch operation {
			case "delete":
				c.Delete(t.Context(), "user:1")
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

func TestFencedConcurrentLoadFailure(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ttl     time.Duration
		wantErr error
	}{
		{"live reservation", time.Minute, nil},
		{"expired reservation", time.Nanosecond, errLoadChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &memoryBackend[int]{fenced: true}
			// Keep expired entries in storage so eviction timing cannot mask item reuse.
			b.once.Do(func() { b.cache = ttlcache.New[string, *atomic.Pointer[int]]() })
			failure := errors.New("second load failed")
			value, err := b.GetOrLoad(t.Context(), "key", tc.ttl, func(ctx context.Context) (int, error) {
				if tc.ttl == time.Nanosecond {
					time.Sleep(time.Millisecond)
				}
				_, err := b.GetOrLoad(ctx, "key", time.Minute, func(context.Context) (int, error) { return 0, failure })
				if !errors.Is(err, failure) {
					t.Fatalf("second load: %v", err)
				}
				return 7, nil
			})
			if !errors.Is(err, tc.wantErr) || (err == nil && value != 7) {
				t.Fatalf("first load = %d, %v", value, err)
			}
			if _, found, _ := b.Get(t.Context(), "key"); found != (tc.wantErr == nil) {
				t.Fatalf("cached entry found=%v", found)
			}
		})
	}
}

func TestOrdinaryInvalidationDetachesLoad(t *testing.T) {
	c := memoryForTest[int](3)
	for _, op := range []string{"delete", "clear", "set"} {
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { close(started); <-release; return 1, nil })
			done <- err
		}()
		<-started
		switch op {
		case "delete":
			c.Delete(t.Context(), "key")
		case "clear":
			c.Clear(t.Context())
		case "set":
			c.Set(t.Context(), "key", 2, time.Minute)
		}
		fresh := make(chan int, 1)
		go func() {
			fresh <- testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { return 2, nil }))
		}()
		select {
		case v := <-fresh:
			if v != 2 {
				t.Error(op, v)
			}
		case <-time.After(time.Second):
			t.Error("new read joined old flight", op)
		}
		close(release)
		if err := <-done; !errors.Is(err, errLoadChanged) {
			t.Fatalf("%s: %v", op, err)
		}
		if v, ok, _ := c.Take(t.Context(), "key"); !ok || v != 2 {
			t.Fatalf("%s: value %d", op, v)
		}
	}
}

func TestUpdateDoesNotBlockReadersOrOverwriteConcurrentSet(t *testing.T) {
	c := memoryForTest[int](3)
	c.Set(t.Context(), "a", 1, time.Minute)
	c.Set(t.Context(), "b", 2, time.Minute)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- c.Update(t.Context(), "a", func(v int, _ bool) (Change[int], error) {
			if v == 1 {
				close(started)
				<-release
			}
			return Replace(v + 1), nil
		})
	}()
	<-started
	reads := make(chan bool, 1)
	go func() {
		a, _, _ := c.Get(t.Context(), "a")
		b, _, _ := c.Get(t.Context(), "b")
		reads <- a == 1 && b == 2 && c.Set(t.Context(), "a", 10, time.Minute) == nil
	}()
	select {
	case ok := <-reads:
		if !ok {
			t.Error("unexpected reads")
		}
	case <-time.After(time.Second):
		t.Error("blocked behind callback")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if v, _, _ := c.Get(t.Context(), "a"); v != 11 {
		t.Fatal(v)
	}
}

func TestConcurrentLoadsAndLoaderError(t *testing.T) {
	c := memoryForTest[int](0)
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

func TestFencedRequestAfterInvalidationDoesNotJoinOldLoad(t *testing.T) {
	for _, operation := range []string{"delete", "clear", "set", "missing-update"} {
		t.Run(operation, func(t *testing.T) {
			c := bindTestBackend(&memoryBackend[int]{fenced: true})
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
	c := memoryForTest[int](2)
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
	c := memoryForTest[int](0)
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

func TestNilInterfaceValueCanBeCached(t *testing.T) {
	c := memoryForTest[any](0)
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
	c := memoryForTest[int](0)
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
	c := memoryForTest[int](0)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("loader panic was not propagated")
			}
		}()
		testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { panic("loader panic") }))
	}()
	if got := testValue(c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { return 8, nil })); got != 8 {
		t.Fatalf("load after panic returned %d", got)
	}
}

func TestFencedReadsAndInvalidationsConverge(t *testing.T) {
	const keyCount = 64
	c := bindTestBackend(&memoryBackend[uint64]{maxEntries: keyCount, fenced: true})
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
				if errors.Is(err, errLoadChanged) {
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
			switch round % 2 {
			case 0:
				err = c.Delete(t.Context(), keys[i])
			case 1:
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
}

func TestTakeAcrossClients(t *testing.T) {
	backend := &memoryBackend[int]{}
	first := bindTestBackend(backend)
	second := bindTestBackend(backend)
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

func memoryForTest[V any](size uint64) Cache[V] {
	return bindTestBackend[V](&memoryBackend[V]{maxEntries: size})
}

func bindTestBackend[V any](b backend[V]) *cache[V] {
	return &cache[V]{resolve: func() (backend[V], error) { return b, nil }}
}

func TestCancelledLoadCannotHandOffAfterInvalidation(t *testing.T) {
	c := NewLocalFenced[int]("cancel-invalidated", 1)
	leader, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := c.GetOrLoad(leader, "x", time.Minute, func(ctx context.Context) (int, error) {
			close(started)
			<-ctx.Done()
			return 0, ctx.Err()
		})
		done <- err
	}()
	<-started
	waiter := joinedContext{t.Context(), make(chan struct{}, 1)}
	result := make(chan error, 1)
	go func() {
		_, err := c.GetOrLoad(waiter, "x", time.Minute, func(context.Context) (int, error) {
			return 1, nil
		})
		result <- err
	}()
	select {
	case <-waiter.joined:
	case <-time.After(time.Second):
		t.Fatal("waiter did not join the load")
	}
	if err := c.Delete(t.Context(), "x"); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, errLoadChanged) {
		t.Fatalf("invalidated waiter returned %v", err)
	}
	if _, found, err := c.Get(t.Context(), "x"); found || err != nil {
		t.Fatalf("invalidated value restored: found=%v err=%v", found, err)
	}
}

func TestSuccessfulWaiterDoesNotReacquireWriteLock(t *testing.T) {
	b := &memoryBackend[int]{}
	b.init()
	b.mu.Lock()
	op := b.begin("x")
	f := newFlight[int]()
	op.flight = f
	b.mu.Unlock()

	ctx := joinedContext{t.Context(), make(chan struct{}, 1)}
	done := make(chan int, 1)
	go func() {
		v, _ := b.GetOrLoad(ctx, "x", time.Minute, func(context.Context) (int, error) { return -1, nil })
		done <- v
	}()
	select {
	case <-ctx.joined:
	case <-time.After(time.Second):
		t.Fatal("waiter did not join the load")
	}
	// Hold the coordination lock across publication and the waiter's return.
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, "x")
	f.value, f.err = 42, nil
	close(f.done)
	select {
	case v := <-done:
		if v != 42 {
			t.Fatal(v)
		}
	case <-time.After(time.Second):
		t.Fatal("waiter needed the write lock after publication")
	}
}

func TestMemoryHitsDuringWriteCoordination(t *testing.T) {
	b := &memoryBackend[int]{}
	ctx := t.Context()
	if err := b.Set(ctx, "x", 42, time.Minute); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	done := make(chan int, 1)
	go func() {
		v, _ := b.GetOrLoad(ctx, "x", time.Minute, func(context.Context) (int, error) { return -1, nil })
		done <- v
	}()
	select {
	case v := <-done:
		if v != 42 {
			t.Fatal(v)
		}
	case <-time.After(time.Second):
		t.Fatal("cache hit waited for write coordination")
	}
}

func TestConcurrentReplacePublishesWholeValues(t *testing.T) {
	type pair struct{ a, b int }
	c := NewLocal[pair]("replace", 1)
	ctx := t.Context()
	if err := c.Set(ctx, "x", pair{}, time.Minute); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 1000 {
			if err := c.Update(ctx, "x", func(pair, bool) (Change[pair], error) {
				return Replace(pair{i, i}), nil
			}); err != nil {
				t.Error(err)
				return
			}
		}
	})
	for range 1000 {
		if v, ok, err := c.Get(ctx, "x"); err != nil || !ok || v.a != v.b {
			t.Errorf("inconsistent read: %v, %v, %v", v, ok, err)
			break
		}
	}
	wg.Wait()
}

func TestReplaceKeepsMemoryDeadline(t *testing.T) {
	b := &memoryBackend[int]{}
	c := bindTestBackend(b)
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

func TestGroupIndexBoundedUnderChurn(t *testing.T) {
	b := &memoryBackend[int]{maxEntries: 32, groups: make(map[string]map[string]struct{})}
	for i := range 1000 {
		if err := b.Set(t.Context(), strconv.Itoa(i)+":a", i, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	if b.indexed > 64 || uint64(len(b.groups)) != b.indexed {
		t.Fatalf("keys=%d groups=%d", b.indexed, len(b.groups))
	}
	for i := 968; i < 1000; i++ {
		prefix := strconv.Itoa(i) + ":"
		if _, found, _ := b.Get(t.Context(), prefix+"a"); !found {
			t.Fatal("premature eviction", i)
		}
		if err := b.deleteGroup(t.Context(), prefix); err != nil {
			t.Fatal(err)
		}
		if _, found, _ := b.Get(t.Context(), prefix+"a"); found {
			t.Fatal("retained", i)
		}
	}
}
