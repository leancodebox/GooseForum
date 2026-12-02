package sharedcache

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dgraph-io/badger/v4"
)

type testBadgerState struct {
	stateStore
	local *badgerStore
}

func useTempBadger(t testing.TB, path string) testBadgerState {
	t.Helper()
	store, err := openBadger(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return testBadgerState{stateStore{backend: func() (State, error) { return store, nil }}, store}
}
func TestReadStateOpensExistingBadgerData(t *testing.T) {
	path := t.TempDir()
	previous, err := badger.Open(badger.DefaultOptions(path).WithLogger(nil))
	if err != nil {
		t.Fatal(err)
	}
	const visitKey = "topic-unseen:v2:visit:7:42"
	const quotaKey = "activation-email:resend:7:20261203"
	const expiredKey = "activation-email:resend:7:20261202"
	visit := append([]byte{1}, binary.BigEndian.AppendUint64(nil, 101)...)
	quota := []byte(`{"count":2,"lastSentAt":1796263200}`)
	expiresAt := uint64(time.Now().Add(45 * time.Minute).Unix())
	err = previous.Update(func(txn *badger.Txn) error {
		for _, entry := range []*badger.Entry{
			{Key: []byte(visitKey), Value: visit, ExpiresAt: expiresAt},
			{Key: []byte(quotaKey), Value: quota, ExpiresAt: expiresAt},
			{Key: []byte(expiredKey), Value: quota, ExpiresAt: expiresAt - 3600},
		} {
			if err := txn.SetEntry(entry); err != nil {
				return err
			}
		}
		return nil
	})
	if err := errors.Join(err, previous.Close()); err != nil {
		t.Fatal(err)
	}
	store := useTempBadger(t, path)
	values, err := store.ReadMany(t.Context(), []string{visitKey, quotaKey, expiredKey})
	if err != nil || len(values) != 2 || !bytes.Equal(values[visitKey], visit) || !bytes.Equal(values[quotaKey], quota) {
		t.Fatalf("ReadState() = %v, %v", values, err)
	}
	if err := store.Update(t.Context(), quotaKey, func([]byte, bool) (Change[[]byte], error) {
		return Keep[[]byte](), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.local.db.View(func(txn *badger.Txn) error {
		for _, key := range []string{visitKey, quotaKey} {
			item, err := txn.Get([]byte(key))
			if err != nil {
				return err
			}
			if item.ExpiresAt() != expiresAt {
				t.Errorf("%q expiry = %d, want %d", key, item.ExpiresAt(), expiresAt)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStateCopiesBytes(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	input := []byte("one")
	if err := writeBadgerState(store, "copy", input, time.Hour); err != nil {
		t.Fatalf("writeBadgerState() error = %v", err)
	}
	input[0] = 'x'

	values, err := store.ReadMany(t.Context(), []string{"copy"})
	if err != nil {
		t.Fatalf("ReadState() error = %v", err)
	}
	got := values["copy"]
	if !bytes.Equal(got, []byte("one")) {
		t.Fatalf("GetBytes() = %q, want one", got)
	}

	got[0] = 'x'
	values, err = store.ReadMany(t.Context(), []string{"copy"})
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if gotAgain := string(values["copy"]); gotAgain != "one" {
		t.Fatalf("Get() after caller change = %q, want one", gotAgain)
	}
}

func TestReadStateReturnsExistingKeysAndCopiesValues(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	if err := writeBadgerState(store, "one", []byte("first"), time.Hour); err != nil {
		t.Fatalf("writeBadgerState(one) error = %v", err)
	}
	if err := writeBadgerState(store, "two", []byte("second"), time.Hour); err != nil {
		t.Fatalf("writeBadgerState(two) error = %v", err)
	}

	got, err := store.ReadMany(t.Context(), []string{"one", "missing", "two", "one"})
	if err != nil {
		t.Fatalf("ReadState() error = %v", err)
	}
	if len(got) != 2 || string(got["one"]) != "first" || string(got["two"]) != "second" {
		t.Fatalf("ReadState() = %#v, want existing values", got)
	}

	got["one"][0] = 'x'
	values, err := store.ReadMany(t.Context(), []string{"one"})
	if err != nil {
		t.Fatalf("Get(one) error = %v", err)
	}
	if again := string(values["one"]); again != "first" {
		t.Fatalf("stored value after caller mutation = %q, want first", again)
	}
}

func TestReadStateRejectsInvalidKeys(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	_, err := store.ReadMany(t.Context(), []string{"valid", ""})
	if !errors.Is(err, errInvalidStateKey) {
		t.Fatalf("ReadState() error = %v, want errInvalidStateKey", err)
	}
}

func TestUpdateStateSetKeepAndCopiesCurrent(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	err := store.Update(t.Context(), "mutate", func(current []byte, exists bool) (Change[[]byte], error) {
		if exists {
			t.Fatal("updater exists = true before first write")
		}
		return SetTTL([]byte("created"), time.Hour), nil
	})
	if err != nil {
		t.Fatalf("UpdateState() set error = %v", err)
	}

	var seen []byte
	err = store.Update(t.Context(), "mutate", func(current []byte, exists bool) (Change[[]byte], error) {
		if !exists || !bytes.Equal(current, []byte("created")) {
			t.Fatalf("updater current = %q exists = %v, want created/true", current, exists)
		}
		seen = append([]byte{}, current...)
		current[0] = 'x'
		return Keep[[]byte](), nil
	})
	if err != nil {
		t.Fatalf("UpdateState() keep error = %v", err)
	}
	if !bytes.Equal(seen, []byte("created")) {
		t.Fatalf("updater saw current = %q, want created", seen)
	}

	err = store.Update(t.Context(), "mutate", func(current []byte, exists bool) (Change[[]byte], error) {
		if !exists || !bytes.Equal(current, []byte("created")) {
			t.Fatalf("updater current after caller change = %q exists = %v, want created/true", current, exists)
		}
		return Keep[[]byte](), nil
	})
	if err != nil {
		t.Fatalf("UpdateState() second keep error = %v", err)
	}
}

func TestUpdateStateTTLExpiry(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	ttl := 1100 * time.Millisecond
	if err := store.Update(t.Context(), "ttl", func(current []byte, exists bool) (Change[[]byte], error) {
		if exists {
			t.Fatal("updater exists = true before first write")
		}
		return SetTTL([]byte("value"), ttl), nil
	}); err != nil {
		t.Fatalf("UpdateState() set ttl error = %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		expired := false
		err := store.Update(t.Context(), "ttl", func(current []byte, exists bool) (Change[[]byte], error) {
			expired = !exists
			return Keep[[]byte](), nil
		})
		if err != nil {
			t.Fatalf("UpdateState() ttl read error = %v", err)
		}
		if expired {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("UpdateState() did not observe ttl expiry")
}

func TestClosedLocalStateRejectsWrites(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	if err := store.Update(t.Context(), "persist", func(current []byte, exists bool) (Change[[]byte], error) {
		return SetTTL([]byte("value"), time.Hour), nil
	}); err != nil {
		t.Fatalf("UpdateState() error = %v", err)
	}
	if err := store.local.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writeBadgerState(store, "after-close", []byte("value"), time.Hour); !errors.Is(err, errStateClosed) {
		t.Fatalf("UpdateState() after CloseState() error = %v, want errStateClosed", err)
	}
}

func TestConcurrentUpdateState(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	const workers = 16
	const increments = 50

	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Go(func() {
			for range increments {
				err := store.Update(t.Context(), "concurrent", func(current []byte, exists bool) (Change[[]byte], error) {
					var value uint64
					if exists && len(current) >= 8 {
						value = binary.BigEndian.Uint64(current)
					}
					value++
					next := make([]byte, 8)
					binary.BigEndian.PutUint64(next, value)
					return SetTTL(next, time.Hour), nil
				})
				if err != nil {
					errs <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("UpdateState() concurrent error = %v", err)
		}
	}

	var got uint64
	err := store.Update(t.Context(), "concurrent", func(current []byte, exists bool) (Change[[]byte], error) {
		if exists && len(current) >= 8 {
			got = binary.BigEndian.Uint64(current)
		}
		return Keep[[]byte](), nil
	})
	if err != nil {
		t.Fatalf("UpdateState() final read error = %v", err)
	}

	if got != workers*increments {
		t.Fatalf("counter = %d, want %d", got, workers*increments)
	}
}

func TestInvalidStateKey(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	err := store.Update(t.Context(), "", func(current []byte, exists bool) (Change[[]byte], error) {
		return SetTTL([]byte("value"), time.Hour), nil
	})
	if !errors.Is(err, errInvalidStateKey) {
		t.Fatalf("UpdateState() error = %v, want errInvalidStateKey", err)
	}
}

func writeBadgerState(store State, key string, value []byte, ttl time.Duration) error {
	return store.Update(context.Background(), key, func([]byte, bool) (Change[[]byte], error) {
		return SetTTL(value, ttl), nil
	})
}

func TestBadgerReplacePreservesDeadlineAndRemove(t *testing.T) {
	store := useTempBadger(t, t.TempDir())

	change := func(next Change[[]byte]) error {
		return store.Update(t.Context(), "x", func([]byte, bool) (Change[[]byte], error) { return next, nil })
	}
	if err := change(SetTTL([]byte("first"), time.Hour)); err != nil {
		t.Fatal(err)
	}
	b := store.local
	deadline := func() uint64 {
		var expires uint64
		err := b.db.View(func(tx *badger.Txn) error {
			item, err := tx.Get([]byte("x"))
			if err == nil {
				expires = item.ExpiresAt()
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return expires
	}
	before := deadline()
	if err := change(Replace([]byte("second"))); err != nil || deadline() != before {
		t.Fatalf("replace deadline: %v", err)
	}
	if err := change(SetTTL([]byte("corrupt"), 0)); !errors.Is(err, ErrInvalidTTL) {
		t.Fatalf("invalid TTL: %v", err)
	}
	values, err := store.ReadMany(t.Context(), []string{"x"})
	if err != nil || string(values["x"]) != "second" {
		t.Fatalf("replace: %v %v", values, err)
	}
	if err := change(Remove[[]byte]()); err != nil {
		t.Fatal(err)
	}
	if err := change(Replace([]byte("third"))); !errors.Is(err, ErrNotFound) {
		t.Fatalf("replace removed entry: %v", err)
	}
}
