package sharedcache

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dgraph-io/badger/v4"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func useTempBadger(t *testing.T) {
	t.Helper()
	resetBadgerForTest()
	preferences.Set("badger.path", t.TempDir())
	t.Cleanup(CloseState)
}

func resetBadgerForTest() {
	CloseState()
	activeBadger = nil
	openBadgerOnce = sync.OnceValues(openBadger)
}

func TestReadStateOpensExistingBadgerData(t *testing.T) {
	useTempBadger(t)
	path := preferences.GetString("badger.path")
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
	values, err := ReadState([]string{visitKey, quotaKey, expiredKey})
	if err != nil || len(values) != 2 || !bytes.Equal(values[visitKey], visit) || !bytes.Equal(values[quotaKey], quota) {
		t.Fatalf("ReadState() = %v, %v", values, err)
	}
	if err := UpdateState(quotaKey, time.Hour, func([]byte, bool) (StateAction, []byte, error) {
		return StateKeep, nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	store, err := openBadgerOnce()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.db.View(func(txn *badger.Txn) error {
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
	useTempBadger(t)

	input := []byte("one")
	if err := writeBadgerState("copy", input, 0); err != nil {
		t.Fatalf("writeBadgerState() error = %v", err)
	}
	input[0] = 'x'

	values, err := ReadState([]string{"copy"})
	if err != nil {
		t.Fatalf("ReadState() error = %v", err)
	}
	got := values["copy"]
	if !bytes.Equal(got, []byte("one")) {
		t.Fatalf("GetBytes() = %q, want one", got)
	}

	got[0] = 'x'
	values, err = ReadState([]string{"copy"})
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if gotAgain := string(values["copy"]); gotAgain != "one" {
		t.Fatalf("Get() after caller change = %q, want one", gotAgain)
	}
}

func TestReadStateReturnsExistingKeysAndCopiesValues(t *testing.T) {
	useTempBadger(t)

	if err := writeBadgerState("one", []byte("first"), 0); err != nil {
		t.Fatalf("writeBadgerState(one) error = %v", err)
	}
	if err := writeBadgerState("two", []byte("second"), 0); err != nil {
		t.Fatalf("writeBadgerState(two) error = %v", err)
	}

	got, err := ReadState([]string{"one", "missing", "two", "one"})
	if err != nil {
		t.Fatalf("ReadState() error = %v", err)
	}
	if len(got) != 2 || string(got["one"]) != "first" || string(got["two"]) != "second" {
		t.Fatalf("ReadState() = %#v, want existing values", got)
	}

	got["one"][0] = 'x'
	values, err := ReadState([]string{"one"})
	if err != nil {
		t.Fatalf("Get(one) error = %v", err)
	}
	if again := string(values["one"]); again != "first" {
		t.Fatalf("stored value after caller mutation = %q, want first", again)
	}
}

func TestReadStateRejectsInvalidKeys(t *testing.T) {
	useTempBadger(t)

	_, err := ReadState([]string{"valid", ""})
	if !errors.Is(err, errInvalidStateKey) {
		t.Fatalf("ReadState() error = %v, want errInvalidStateKey", err)
	}
}

func TestUpdateStateSetKeepAndCopiesCurrent(t *testing.T) {
	useTempBadger(t)

	err := UpdateState("mutate", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
		if exists {
			t.Fatal("updater exists = true before first write")
		}
		return StateSet, []byte("created"), nil
	})
	if err != nil {
		t.Fatalf("UpdateState() set error = %v", err)
	}

	var seen []byte
	err = UpdateState("mutate", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
		if !exists || !bytes.Equal(current, []byte("created")) {
			t.Fatalf("updater current = %q exists = %v, want created/true", current, exists)
		}
		seen = append([]byte{}, current...)
		current[0] = 'x'
		return StateKeep, nil, nil
	})
	if err != nil {
		t.Fatalf("UpdateState() keep error = %v", err)
	}
	if !bytes.Equal(seen, []byte("created")) {
		t.Fatalf("updater saw current = %q, want created", seen)
	}

	err = UpdateState("mutate", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
		if !exists || !bytes.Equal(current, []byte("created")) {
			t.Fatalf("updater current after caller change = %q exists = %v, want created/true", current, exists)
		}
		return StateKeep, nil, nil
	})
	if err != nil {
		t.Fatalf("UpdateState() second keep error = %v", err)
	}
}

func TestUpdateStateTTLExpiry(t *testing.T) {
	useTempBadger(t)

	ttl := 1100 * time.Millisecond
	if err := UpdateState("ttl", ttl, func(current []byte, exists bool) (StateAction, []byte, error) {
		if exists {
			t.Fatal("updater exists = true before first write")
		}
		return StateSet, []byte("value"), nil
	}); err != nil {
		t.Fatalf("UpdateState() set ttl error = %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		expired := false
		err := UpdateState("ttl", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
			expired = !exists
			return StateKeep, nil, nil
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

func TestCloseStatePreventsReconnect(t *testing.T) {
	useTempBadger(t)

	if err := UpdateState("persist", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
		return StateSet, []byte("value"), nil
	}); err != nil {
		t.Fatalf("UpdateState() error = %v", err)
	}
	CloseState()
	if err := writeBadgerState("after-close", []byte("value"), 0); !errors.Is(err, errStateClosed) {
		t.Fatalf("UpdateState() after CloseState() error = %v, want errStateClosed", err)
	}
}

func TestCloseStateBeforeConnectDoesNotOpenStore(t *testing.T) {
	resetBadgerForTest()
	preferences.Set("badger.path", t.TempDir())

	CloseState()
	badgerMu.RLock()
	got := activeBadger
	badgerMu.RUnlock()
	if got != nil {
		t.Fatal("CloseState() before Connect opened store")
	}
}

func TestConcurrentUpdateState(t *testing.T) {
	useTempBadger(t)

	const workers = 16
	const increments = 50

	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Go(func() {
			for range increments {
				err := UpdateState("concurrent", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
					var value uint64
					if exists && len(current) >= 8 {
						value = binary.BigEndian.Uint64(current)
					}
					value++
					next := make([]byte, 8)
					binary.BigEndian.PutUint64(next, value)
					return StateSet, next, nil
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
	err := UpdateState("concurrent", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
		if exists && len(current) >= 8 {
			got = binary.BigEndian.Uint64(current)
		}
		return StateKeep, nil, nil
	})
	if err != nil {
		t.Fatalf("UpdateState() final read error = %v", err)
	}

	if got != workers*increments {
		t.Fatalf("counter = %d, want %d", got, workers*increments)
	}
}

func TestInvalidStateKey(t *testing.T) {
	useTempBadger(t)

	err := UpdateState("", 0, func(current []byte, exists bool) (StateAction, []byte, error) {
		return StateSet, []byte("value"), nil
	})
	if !errors.Is(err, errInvalidStateKey) {
		t.Fatalf("UpdateState() error = %v, want errInvalidStateKey", err)
	}
}

func writeBadgerState(key string, value []byte, ttl time.Duration) error {
	return UpdateState(key, ttl, func([]byte, bool) (StateAction, []byte, error) {
		return StateSet, value, nil
	})
}
