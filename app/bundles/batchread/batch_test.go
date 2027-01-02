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

func TestBatchOverload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		block := make(chan struct{})
		reader := New(func(ctx context.Context, keys []int) (map[int]int, error) {
			<-block
			return map[int]int{1: 42}, nil
		})
		for range maxBatches {
			go func() {
				if got, err := reader.Get(t.Context(), 1); err != nil || got != 42 {
					t.Errorf("accepted batch: %d, %v", got, err)
				}
			}()
			synctest.Wait()
			time.Sleep(2 * time.Millisecond)
			synctest.Wait()
		}
		if _, err := reader.Get(t.Context(), 1); !errors.Is(err, ErrOverloaded) {
			t.Errorf("saturated reader: %v", err)
		}
		close(block)
		synctest.Wait()
		if got, err := reader.Get(t.Context(), 1); err != nil || got != 42 {
			t.Fatalf("after overload: %d, %v", got, err)
		}
	})
}

func TestBatchPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		reader := New(func(context.Context, []int) (map[int]int, error) {
			calls++
			if calls == 1 {
				panic("test loader")
			}
			return map[int]int{1: 42}, nil
		})
		for range 3 {
			go func() {
				if _, err := reader.Get(t.Context(), 1); !errors.Is(err, ErrLoadPanic) {
					t.Errorf("panic result: %v", err)
				}
			}()
		}
		synctest.Wait()
		time.Sleep(2 * time.Millisecond)
		synctest.Wait()
		if reader.active != 0 {
			t.Fatal("panic leaked a batch slot")
		}
		if got, err := reader.Get(t.Context(), 1); err != nil || got != 42 {
			t.Fatalf("after panic: %d, %v", got, err)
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

func TestGetManySharesQueryButNotOtherKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		reader := New(func(_ context.Context, keys []int) (map[int]int, error) {
			calls++
			result := make(map[int]int)
			for _, k := range keys {
				result[k] = k
			}
			return result, nil
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			v, err := reader.Get(t.Context(), 3)
			if err != nil || v != 3 {
				t.Errorf("single=%d err=%v", v, err)
			}
		}()
		synctest.Wait()
		rows, err := reader.GetMany(t.Context(), []int{1, 2})
		<-done
		if err != nil || len(rows) != 2 || rows[1] != 1 || rows[2] != 2 || calls != 1 {
			t.Fatalf("rows=%v calls=%d error=%v", rows, calls, err)
		}
		if _, err := reader.GetMany(t.Context(), make([]int, maxKeys+1)); !errors.Is(err, ErrOverloaded) {
			t.Fatal(err)
		}
	})
}
