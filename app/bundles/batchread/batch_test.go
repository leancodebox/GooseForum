package batchread

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestBatchBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := make(chan struct{})
		calls := 0
		reader := New(func(ctx context.Context, keys []int) (map[int]int, error) {
			calls++
			if calls == 1 {
				if len(keys) != 2 {
					t.Errorf("expected 2 distinct keys, got %v", keys)
				}
				<-block
				return map[int]int{1: 11, 2: 22}, nil
			}
			return map[int]int{}, nil
		})
		for _, k := range []int{1, 1, 2} {
			go func() {
				v, err := reader.Get(t.Context(), k)
				if err != nil || v != k*11 {
					t.Errorf("key %d: %d, %v", k, v, err)
				}
			}()
		}
		synctest.Wait()
		time.Sleep(2 * time.Millisecond)
		synctest.Wait()
		// A new request after revocation must not join the old in-flight read.
		v, err := reader.Get(t.Context(), 1)
		close(block)
		synctest.Wait()
		if v != 0 || err != nil || calls != 2 {
			t.Fatalf("second read: %d, %v, calls=%d", v, err, calls)
		}
	})
}

func TestBatchFailure(t *testing.T) {
	fail := errors.New("load failed")
	reader := New(func(context.Context, []int) (map[int]bool, error) { return map[int]bool{1: true}, fail })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := reader.Get(ctx, 1); got || !errors.Is(err, context.Canceled) {
		t.Fatal(got, err)
	}
	if got, err := reader.Get(t.Context(), 1); got || !errors.Is(err, fail) {
		t.Fatal(got, err)
	}
}
