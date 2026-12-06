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
	for i := range snapshots {
		client := redis.NewClient(opts)
		t.Cleanup(func() { client.Close() })
		domain := New(topic, func(context.Context) error { snapshots[i].Store(source.Load()); return nil })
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
