package sharedcache

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dgraph-io/badger/v4"
	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func useRedisState(t *testing.T) *redisBackend[[]byte] {
	t.Helper()
	_, options := redistest.Probe(t)
	client := redis.NewClient(options)
	original := selection
	selection = &backendSelection{driver: "redis", redis: client, prefix: "test-" + uuid.NewString()}
	backend := redisState()
	t.Cleanup(func() {
		selection = original
		if err := backend.Clear(); err != nil {
			t.Error(err)
		}
		_ = client.Close()
	})
	return backend
}

func TestRedisStateBatchAndAtomicUpdates(t *testing.T) {
	backend := useRedisState(t)
	if err := UpdateState("persistent", 0, func([]byte, bool) (StateAction, []byte, error) {
		return StateSet, []byte("saved"), nil
	}); err != nil {
		t.Fatal(err)
	}
	const workers = 5
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range 8 {
				if err := UpdateState("count", time.Minute, func(current []byte, exists bool) (StateAction, []byte, error) {
					if !exists {
						return StateSet, []byte{1}, nil
					}
					return StateSet, []byte{current[0] + 1}, nil
				}); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	values, err := ReadState([]string{"count", "persistent", "missing", "count"})
	if err != nil || len(values) != 2 || !bytes.Equal(values["count"], []byte{workers * 8}) || string(values["persistent"]) != "saved" {
		t.Fatalf("ReadState = %v, %v", values, err)
	}
	before, err := backend.client.HPExpireTime(t.Context(), backend.namespace, redisEntry+"count", redisEntry+"persistent").Result()
	if err != nil || len(before) != 2 || before[0] <= 0 || before[1] != -1 {
		t.Fatalf("deadlines = %v, %v", before, err)
	}
	if err := UpdateState("count", time.Hour, func(current []byte, _ bool) (StateAction, []byte, error) {
		current[0] = 0
		return StateKeep, nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	rejected := errors.New("quota rejected")
	if err := UpdateState("count", time.Hour, func([]byte, bool) (StateAction, []byte, error) {
		return StateSet, []byte{0}, rejected
	}); !errors.Is(err, rejected) {
		t.Fatalf("UpdateState = %v, want callback error", err)
	}
	after, err := backend.client.HPExpireTime(t.Context(), backend.namespace, redisEntry+"count").Result()
	if err != nil || len(after) != 1 || after[0] != before[0] {
		t.Fatalf("deadline changed: before=%v after=%v err=%v", before, after, err)
	}
	values, err = ReadState([]string{"count"})
	if err != nil || !bytes.Equal(values["count"], []byte{workers * 8}) {
		t.Fatalf("value changed during keep or rejected update: %v, %v", values, err)
	}
}

func TestRedisBadgerStateImportPreservesExpiry(t *testing.T) {
	backend := useRedisState(t)
	first, second := t.TempDir(), t.TempDir()
	savedPath := preferences.GetString("badger.path", "./storage/badger")
	preferences.Set("badger.path", first)
	t.Cleanup(func() { preferences.Set("badger.path", savedPath) })
	shortExpiry := uint64(time.Now().Add(15 * time.Minute).Unix())
	longExpiry := shortExpiry + 3600
	const visit = "topic-unseen:v2:visit:7:42"
	const quota = "activation-email:resend:7:20261203"
	const expired = "activation-email:resend:7:20261202"
	writeImportFixture(t, first,
		&badger.Entry{Key: []byte(visit), Value: []byte{5}, ExpiresAt: shortExpiry},
		&badger.Entry{Key: []byte(quota), Value: []byte{1}, ExpiresAt: shortExpiry},
		&badger.Entry{Key: []byte(expired), Value: []byte{2}, ExpiresAt: shortExpiry - 3600},
		&badger.Entry{Key: []byte("other-key"), Value: []byte("keep in Badger"), ExpiresAt: longExpiry})
	writeImportFixture(t, second,
		&badger.Entry{Key: []byte(quota), Value: []byte{2}, ExpiresAt: longExpiry})
	rules := []StateImportRule{
		{Prefix: "topic-unseen:v2:visit:", Merge: func(_, next []byte) ([]byte, error) { return next, nil }},
		{Prefix: "activation-email:resend:", Merge: func(previous, next []byte) ([]byte, error) {
			total := next[0]
			if previous != nil {
				total += previous[0]
			}
			return []byte{total}, nil
		}},
	}
	paths := []string{first, second}
	if err := CheckStateMigration(); err == nil {
		t.Fatal("startup accepted an unimported local Badger directory")
	}
	stats, err := ImportBadgerState(t.Context(), paths, rules, false)
	if err != nil || stats.Eligible[rules[0].Prefix] != 1 || stats.Eligible[rules[1].Prefix] != 2 || stats.Imported != 0 {
		t.Fatalf("preview = %+v, %v", stats, err)
	}
	if n, err := backend.client.Exists(t.Context(), backend.namespace).Result(); n != 0 || err != nil {
		t.Fatalf("preview wrote Redis state: %d, %v", n, err)
	}
	stats, err = ImportBadgerState(t.Context(), paths, rules, true)
	if err != nil || stats.Imported != 2 {
		t.Fatalf("import = %+v, %v", stats, err)
	}
	if err := CheckStateMigration(); err != nil {
		t.Fatal(err)
	}
	values, err := ReadState([]string{visit, quota, expired, "other-key"})
	if err != nil || len(values) != 2 || !bytes.Equal(values[visit], []byte{5}) || !bytes.Equal(values[quota], []byte{3}) {
		t.Fatalf("imported state = %v, %v", values, err)
	}
	deadlines, err := backend.client.HPExpireTime(t.Context(), backend.namespace, redisEntry+visit, redisEntry+quota).Result()
	if err != nil || len(deadlines) != 2 || deadlines[0] != int64(shortExpiry)*1000 || deadlines[1] != int64(longExpiry)*1000 {
		t.Fatalf("deadlines = %v, %v", deadlines, err)
	}
	if err := UpdateState(quota, time.Minute, func([]byte, bool) (StateAction, []byte, error) {
		return StateSet, []byte{4}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportBadgerState(t.Context(), paths, rules, true); err == nil {
		t.Fatal("reimport overwrote an active Redis namespace")
	}
	values, err = ReadState([]string{quota})
	if err != nil || !bytes.Equal(values[quota], []byte{4}) {
		t.Fatalf("live quota after reimport = %v, %v", values, err)
	}
}

func TestRedisBadgerImportFailureLeavesDestinationEmpty(t *testing.T) {
	backend := useRedisState(t)
	first, second := t.TempDir(), t.TempDir()
	writeImportFixture(t, first, badger.NewEntry([]byte("test:ok"), []byte("valid")))
	writeImportFixture(t, second, badger.NewEntry([]byte("test:bad"), []byte("invalid")))
	rule := StateImportRule{Prefix: "test:", Merge: func(_, next []byte) ([]byte, error) {
		if string(next) != "valid" {
			return nil, errors.New("invalid test value")
		}
		return next, nil
	}}
	if _, err := ImportBadgerState(t.Context(), []string{first, second}, []StateImportRule{rule}, true); err == nil || !strings.Contains(err.Error(), "invalid test value") {
		t.Fatalf("import error = %v", err)
	}
	if n, err := backend.client.Exists(t.Context(), backend.namespace).Result(); n != 0 || err != nil {
		t.Fatalf("failed import published state: %d, %v", n, err)
	}
	if _, err := ImportBadgerState(t.Context(), []string{first}, []StateImportRule{rule}, true); err != nil {
		t.Fatalf("retry with a valid dataset failed: %v", err)
	}
}

func TestRedisBadgerImportRejectsLostStaging(t *testing.T) {
	backend := useRedisState(t)
	stage := &redisBackend[[]byte]{client: backend.client, namespace: backend.namespace + ":import"}
	if err := beginStateImport.Run(t.Context(), stage.client, []string{stage.namespace}, stateImportMarker).Err(); err != nil {
		t.Fatal(err)
	}
	if err := stage.Clear(); err != nil {
		t.Fatal(err)
	}
	rule := StateImportRule{Prefix: "state:", Merge: func(_, value []byte) ([]byte, error) { return value, nil }}
	if err := stageStateImport(t.Context(), stage, rule, []stateImportRecord{{key: "state:1", value: []byte("new")}}, false); err == nil {
		t.Fatal("import recreated a lost staging key")
	}
	if err := publishStateImport.Run(t.Context(), backend.client, []string{stage.namespace, backend.namespace}, stateImportMarker).Err(); err == nil {
		t.Fatal("import published a lost staging key")
	}
}

func writeImportFixture(t *testing.T, path string, entries ...*badger.Entry) {
	t.Helper()
	db, err := badger.Open(badger.DefaultOptions(path).WithLogger(nil))
	if err != nil {
		t.Fatal(err)
	}
	err = db.Update(func(txn *badger.Txn) error {
		for _, entry := range entries {
			if err := txn.SetEntry(entry); err != nil {
				return err
			}
		}
		return nil
	})
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
}
