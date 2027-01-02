package configbroadcast

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func TestCommittedRefreshWaitsForEarlierLoad(t *testing.T) {
	var source, snapshot atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	d := New("example", func(context.Context) error {
		value := source.Load()
		if value == 0 {
			close(entered)
			<-release
		}
		snapshot.Store(value)
		return nil
	})
	done := make(chan error, 1)
	go func() { done <- d.Refresh(t.Context()) }()
	<-entered
	source.Store(1)
	saved := make(chan error, 1)
	go func() { saved <- d.Refresh(t.Context()) }()
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := <-saved; err != nil || snapshot.Load() != 1 {
		t.Fatalf("after save: %d, %v", snapshot.Load(), err)
	}
}

func TestReconcileWithoutNotification(t *testing.T) {
	var source, snapshot atomic.Int32
	d := New("example", func(context.Context) error { snapshot.Store(source.Load()); return nil })
	stop, err := d.listen(t.Context(), transport{}, nil, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	source.Store(2)
	deadline := time.Now().Add(time.Second)
	for snapshot.Load() != 2 {
		if time.Now().After(deadline) {
			t.Fatal("missed change was not reloaded")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRedisBroadcastReachesEverySubscriber(t *testing.T) {
	_, opts := redistest.Probe(t)
	prefix := "test:config:" + uuid.NewString() + ":"
	publisher := redis.NewClient(opts)
	defer publisher.Close()
	const topic = "storage.writeTargets.changed"
	var source atomic.Int32
	var snapshots [2]atomic.Int32
	var sender string
	for i := range snapshots {
		client := redis.NewClient(opts)
		t.Cleanup(func() { client.Close() })
		domain := New(topic, func(context.Context) error { snapshots[i].Store(source.Load()); return nil })
		if i == 0 {
			sender = domain.sender
		}
		stop, err := domain.listen(t.Context(), transport{client: client, prefix: prefix}, nil, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := stop(); err != nil {
				t.Error(err)
			}
		})
	}
	source.Store(1)
	n, err := publisher.Publish(t.Context(), prefix+topic, "").Result()
	if err != nil || n != 2 {
		t.Fatalf("publish had %d subscribers: %v", n, err)
	}
	limit := time.Now().Add(3 * time.Second)
	for snapshots[0].Load() != 1 || snapshots[1].Load() != 1 {
		if time.Now().After(limit) {
			t.Fatal("one or more online subscribers missed the change")
		}
		time.Sleep(time.Millisecond)
	}
	source.Store(2)
	if err := publisher.Publish(t.Context(), prefix+topic, sender).Err(); err != nil {
		t.Fatal(err)
	}
	for snapshots[1].Load() != 2 {
		if time.Now().After(limit) {
			t.Fatal("remote notification missed")
		}
		time.Sleep(time.Millisecond)
	}
	// Repeated local notifications must not trigger another database load.
	for range 5 {
		if err := publisher.Publish(t.Context(), prefix+topic, sender).Err(); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(20 * time.Millisecond)
	if snapshots[0].Load() != 1 {
		t.Fatal("sender refreshed its own publication")
	}
}

func TestStopWhileRefreshIsQueued(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		entered, release := make(chan struct{}), make(chan struct{})
		d := New("queued", func(ctx context.Context) error {
			if calls.Add(1) == 2 {
				close(entered)
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		})
		stop, err := d.listen(t.Context(), transport{}, nil, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		active := make(chan error, 1)
		go func() { active <- d.Refresh(t.Context()) }()
		<-entered
		defer func() {
			close(release)
			if err := <-active; err != nil {
				t.Errorf("active refresh: %v", err)
			}
		}()
		time.Sleep(time.Second)
		synctest.Wait() // The reconciliation tick has fired; its refresh is waiting for the permit.
		stopped := make(chan error, 1)
		go func() { stopped <- stop() }()
		synctest.Wait()
		select {
		case err := <-stopped:
			if err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("listener shutdown waited for the active refresh to release its permit")
		}
		if calls.Load() != 2 {
			t.Fatal("queued refresh entered the loader during shutdown")
		}
	})
}

func TestSnapshotReadersAndCancellation(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	n := 0
	s := NewSnapshot("test", func(context.Context) (*int, error) {
		n++
		if n == 2 {
			close(started)
			<-release
		}
		return new(n), nil
	})
	if err := s.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Refresh(ctx) }()
	<-started
	if *s.Load() != 1 {
		t.Error("incomplete publication")
	}
	cancel()
	close(release)
	if err := <-done; err == nil || *s.Load() != 1 {
		t.Error("cancelled publication")
	}
	if err := s.Refresh(t.Context()); err != nil || *s.Load() != 3 {
		t.Fatal("refresh did not recover", err)
	}
}

func TestScheduledChangesShareOneTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		d := New("counts", func(context.Context) error { calls.Add(1); return nil })
		stop, err := d.listen(t.Context(), transport{}, nil, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		for range 10 {
			d.ScheduleRefresh(time.Second)
			time.Sleep(90 * time.Millisecond)
		}
		if calls.Load() != 1 {
			t.Fatal("early reload")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatalf("loads including warmup: %d", calls.Load())
		}
		d.ScheduleRefresh(time.Second)
		synctest.Wait()
		if err := stop(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		if calls.Load() != 2 {
			t.Fatal("refresh after stop")
		}
	})
}

func TestRefreshRecoversLoaderPanic(t *testing.T) {
	calls := 0
	d := NewSnapshot("panic", func(context.Context) (*int, error) {
		calls++
		if calls == 2 {
			panic("bad load")
		}
		return new(calls), nil
	})
	if err := d.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := d.Refresh(t.Context()); err == nil || *d.Load() != 1 {
		t.Fatal("panic replaced snapshot")
	}
	if err := d.Refresh(t.Context()); err != nil || *d.Load() != 3 {
		t.Fatal("failed to resume")
	}
}
