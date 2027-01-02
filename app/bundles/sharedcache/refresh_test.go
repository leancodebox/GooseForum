package sharedcache

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/internal/redistest"
)

func TestRefreshDoesNotBlockOrRestoreInvalidatedValue(t *testing.T) {
	for _, mode := range []string{"publish", "clear", "failure", "replace"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			c := NewLocalRefreshing[int]("test-refresh", 4, time.Minute)
			if err := c.store.Set(ctx, "refresh:k", refreshValue[int]{Value: 1, Token: "v1"}, time.Minute); err != nil {
				t.Fatal(err)
			}
			started, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			load := func(context.Context) (int, error) {
				if calls.Add(1) == 1 {
					close(started)
				}
				<-release
				if mode == "failure" {
					return 0, errors.New("unavailable")
				}
				return 2, nil
			}
			reads := make(chan bool, 1)
			go func() {
				for range 10 {
					v, err := c.GetOrLoad(ctx, "k", load)
					if err != nil || v != 1 {
						reads <- false
						return
					}
				}
				reads <- true
			}()
			select {
			case ok := <-reads:
				if !ok {
					t.Error("lost old value")
				}
			case <-time.After(time.Second):
				t.Error("read waited for refresh")
			}
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Error("refresh did not start")
			}
			switch mode {
			case "clear":
				c.Clear(ctx)
			case "replace":
				c.store.Set(ctx, "refresh:k", c.snapshot(3), time.Minute)
			}
			close(release)
			c.wg.Wait()
			c.stop()
			if calls.Load() != 1 {
				t.Fatalf("loads=%d", calls.Load())
			}
			v, err := c.GetOrLoad(ctx, "k", func(context.Context) (int, error) { return 4, nil })
			if err != nil || v != map[string]int{"publish": 2, "clear": 4, "replace": 3, "failure": 1}[mode] {
				t.Fatalf("value=%d err=%v", v, err)
			}
		})
	}
}

func TestGroupInvalidation(t *testing.T) {
	check := func(t *testing.T, a, b GroupedCache[int]) {
		ctx := t.Context()
		for _, key := range []string{"1[*]:a", "1[*]:b", "10:b"} {
			if err := a.Set(ctx, key, 7, time.Minute); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.DeleteGroup(ctx, "1"); err == nil {
			t.Fatal("accepted partial group")
		}
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := a.GetOrLoad(ctx, "1[*]:loading", time.Minute, func(context.Context) (int, error) {
				close(started)
				<-release
				return 9, nil
			})
			done <- err
		}()
		select {
		case <-started:
		case err := <-done:
			t.Fatalf("load failed: %v", err)
		}
		err := b.DeleteGroup(ctx, "1[*]:")
		close(release)
		if err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, errLoadChanged) {
			t.Fatalf("late fill: %v", err)
		}
		for _, key := range []string{"1[*]:a", "1[*]:b", "1[*]:loading", "10:b"} {
			if _, ok, err := a.Get(ctx, key); err != nil || ok != (key == "10:b") {
				t.Errorf("%s found=%v err=%v", key, ok, err)
			}
		}
		b.DeleteGroup(ctx, "10:")
	}
	t.Run("memory", func(t *testing.T) {
		c := bindTestBackend[int](&memoryBackend[int]{groups: make(map[string]map[string]struct{})})
		c.grouped = true
		check(t, c, c)
	})
	t.Run("redis", func(t *testing.T) {
		_, opts := redistest.Probe(t)
		first, second, _ := redisTestPair[int](t, opts)
		a, b := bindTestBackend[int](first.redis), bindTestBackend[int](second.redis)
		first.redis.policy, second.redis.policy = grouped, grouped
		a.grouped, b.grouped = true, true
		check(t, a, b)
	})
}

func TestRedisRefreshCannotOverwriteAnotherNode(t *testing.T) {
	_, opts := redistest.Probe(t)
	a, b, _ := redisTestPair[refreshValue[int]](t, opts)
	c := refreshing("distributed", time.Minute, a.Cache)
	ctx := t.Context()
	if err := a.Set(ctx, "refresh:list", refreshValue[int]{Value: 1, Token: "initial"}, time.Minute); err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	v, err := c.GetOrLoad(ctx, "list", func(context.Context) (int, error) { close(started); <-release; return 2, nil })
	if err != nil || v != 1 {
		t.Fatalf("initial read: %v, %v", v, err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("refresh did not start")
	}
	err = b.Set(ctx, "refresh:list", c.snapshot(3), time.Minute)
	close(release)
	c.wg.Wait()
	c.stop()
	if err != nil {
		t.Fatal(err)
	}
	saved, found, err := a.Get(ctx, "refresh:list")
	if err != nil || !found || saved.Value != 3 {
		t.Fatalf("remote update lost: %v %v %v", saved, found, err)
	}
}

func TestStopCancelsRefresh(t *testing.T) {
	c := NewLocalRefreshing[int]("stop", 1, time.Minute)
	started := make(chan struct{})
	c.schedule("key", "token", func(ctx context.Context) (int, error) {
		close(started)
		<-ctx.Done()
		return 0, ctx.Err()
	})
	<-started
	done := make(chan error, 1)
	go func() { done <- c.stop() }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("shutdown waited for loader timeout")
	}
}

func TestWaiterCancellationAndConflicts(t *testing.T) {
	check := func(t *testing.T, c Cache[int]) {
		ctx := t.Context()
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := c.GetOrLoad(ctx, "k", time.Minute, func(context.Context) (int, error) {
				close(started)
				<-release
				return 1, nil
			})
			done <- err
		}()
		select {
		case <-started:
		case err := <-done:
			t.Fatal(err)
		}
		wait, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()
		waiter := make(chan error, 1)
		go func() {
			_, err := c.GetOrLoad(wait, "k", time.Minute, func(context.Context) (int, error) { return 0, errors.New("duplicate load") })
			waiter <- err
		}()
		select {
		case err := <-waiter:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Error(err)
			}
		case <-time.After(time.Second):
			t.Error("cancelled waiter blocked")
		}
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		calls := 0
		err := c.Update(ctx, "missing", func(int, bool) (Change[int], error) {
			calls++
			if err := c.Delete(ctx, "missing"); err != nil {
				return Keep[int](), err
			}
			return SetTTL(2, time.Minute), nil
		})
		if !errors.Is(err, ErrConflict) || calls != updateAttempts {
			t.Fatalf("conflict after %d calls: %v", calls, err)
		}
		if _, ok, err := c.Get(ctx, "missing"); ok || err != nil {
			t.Fatalf("invalidated entry reappeared: %v", err)
		}
	}
	t.Run("memory", func(t *testing.T) { check(t, NewFenced[int]("waiter", 1)) })
	t.Run("redis", func(t *testing.T) {
		_, opts := redistest.Probe(t)
		a, _, _ := redisTestPair[int](t, opts)
		a.redis.policy = fenced
		check(t, a)
	})
}

// The waiter's Done is inspected only after joining the current flight.
type joinedContext struct {
	context.Context
	joined chan struct{}
}

func (w joinedContext) Done() <-chan struct{} {
	select {
	case w.joined <- struct{}{}:
	default:
	}
	return w.Context.Done()
}

func TestCancelledLeaderDoesNotFailLiveWaiter(t *testing.T) {
	c := NewLocal[int]("cancel", 1)
	leader, cancel := context.WithCancel(t.Context())
	defer cancel()
	started, done := make(chan struct{}), make(chan error, 1)
	go func() {
		_, err := c.GetOrLoad(leader, "k", time.Minute, func(ctx context.Context) (int, error) {
			close(started)
			<-ctx.Done()
			return 0, ctx.Err()
		})
		done <- err
	}()
	<-started
	ctx := joinedContext{t.Context(), make(chan struct{}, 1)}
	go func() {
		select {
		case <-ctx.joined:
			cancel()
		case <-ctx.Context.Done():
		}
	}()
	v, err := c.GetOrLoad(ctx, "k", time.Minute, func(context.Context) (int, error) { return 9, nil })
	if e := <-done; !errors.Is(e, context.Canceled) || v != 9 || err != nil {
		t.Fatalf("leader=%v waiter=%d,%v", e, v, err)
	}
}

func TestRefreshFailureDoesNotLoop(t *testing.T) {
	c := NewLocalRefreshing[int]("retry", 1, time.Minute)
	defer c.stop()
	ctx := t.Context()
	if err := c.store.Set(ctx, "refresh:k", refreshValue[int]{Value: 1, Token: "old", RefreshAt: time.Now().Add(-time.Second)}, time.Minute); err != nil {
		t.Fatal(err)
	}
	calls := 0
	for range 10 {
		v, e := c.GetOrLoad(ctx, "k", func(context.Context) (int, error) { calls++; return 0, errors.New("offline") })
		c.wg.Wait()
		if e != nil || v != 1 {
			t.Fatal(v, e)
		}
	}
	if calls != 1 {
		t.Fatalf("failed refresh ran %d times", calls)
	}
}

func TestKeepDuringOrdinaryLoad(t *testing.T) {
	check := func(t *testing.T, c Cache[int]) {
		v, err := c.GetOrLoad(t.Context(), "k", time.Minute, func(ctx context.Context) (int, error) {
			return 7, c.Update(ctx, "k", func(int, bool) (Change[int], error) { return Keep[int](), nil })
		})
		if v != 7 || err != nil {
			t.Fatal(v, err)
		}
	}
	t.Run("memory", func(t *testing.T) { check(t, NewLocal[int]("keep", 1)) })
	t.Run("redis", func(t *testing.T) { _, opts := redistest.Probe(t); a, _, _ := redisTestPair[int](t, opts); check(t, a) })
}
