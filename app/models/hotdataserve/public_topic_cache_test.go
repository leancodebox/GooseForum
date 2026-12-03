package hotdataserve

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestPublicTopicMaxCacheCoalescesAndInvalidates(t *testing.T) {
	ClearPublicTopicMaxCache()
	t.Cleanup(ClearPublicTopicMaxCache)
	var calls atomic.Int32
	load := func() (uint64, error) { calls.Add(1); return 42, nil }
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := loadPublicTopicMax(load)
			if id != 42 || err != nil {
				t.Errorf("id=%d err=%v", id, err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("loads=%d", calls.Load())
	}
	ClearTopicListCache()
	if _, err := loadPublicTopicMax(load); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("invalidation did not reload: %d", calls.Load())
	}
}

func TestPublicMaxInvalidationDuringLoad(t *testing.T) {
	ClearPublicTopicMaxCache()
	t.Cleanup(ClearPublicTopicMaxCache)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = loadPublicTopicMax(func() (uint64, error) {
			close(started)
			<-release
			return 10, nil
		})
	}()
	<-started
	ClearPublicTopicMaxCache()
	current, err := loadPublicTopicMax(func() (uint64, error) { return 11, nil })
	close(release)
	<-done
	if current != 11 || err != nil {
		t.Fatalf("new request read %d, %v", current, err)
	}
	current, err = loadPublicTopicMax(func() (uint64, error) {
		t.Error("fresh entry was lost")
		return 0, nil
	})
	if current != 11 || err != nil {
		t.Fatalf("old load replaced new maximum: %d, %v", current, err)
	}
}
