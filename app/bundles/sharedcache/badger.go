package sharedcache

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/dgraph-io/badger/v4"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
)

var (
	badgerMu       sync.RWMutex
	activeBadger   *badgerStore
	openBadgerOnce = sync.OnceValues(openBadger)

	errStateClosed = errors.New("kvstore: closed")
)

const maxWriteConflictRetries = 32

// badgerStore opens once per process, on the first state read or update.
type badgerStore struct {
	db      *badger.DB
	stopGC  chan struct{}
	gcWg    sync.WaitGroup
	closeMu sync.RWMutex
	closed  bool
}

func openBadger() (*badgerStore, error) {
	path := badgerPath()
	opts := badger.DefaultOptions(path).WithLogger(nil)
	database, err := badger.Open(opts)
	if err != nil {
		slog.Error("kvstore: failed to open database", "path", path, "error", err)
		return nil, fmt.Errorf("kvstore: open database: %w", err)
	}

	instance := &badgerStore{
		db:     database,
		stopGC: make(chan struct{}),
	}
	instance.gcWg.Add(1)
	go instance.runGC()

	badgerMu.Lock()
	activeBadger = instance
	badgerMu.Unlock()

	closer.RegisterPriority(closer.PriorityDatabase, func() error {
		instance.close()
		return nil
	})
	return instance, nil
}

func (s *badgerStore) update(fn func(database *badger.DB) error) error {
	var err error
	for attempt := 0; attempt <= maxWriteConflictRetries; attempt++ {
		err = s.withDB(fn)
		if !errors.Is(err, badger.ErrConflict) {
			return err
		}
		// Badger 的读改写事务在并发更新同一 key 时可能冲突，基础层统一短重试。
		time.Sleep(time.Duration(attempt+1) * time.Millisecond)
	}
	return fmt.Errorf("kvstore: write conflict after %d retries: %w", maxWriteConflictRetries, err)
}

func (s *badgerStore) withDB(fn func(database *badger.DB) error) error {
	s.closeMu.RLock()
	defer s.closeMu.RUnlock()
	if s.closed {
		return errStateClosed
	}
	return fn(s.db)
}

func newBadgerEntry(key string, value []byte, ttl time.Duration) *badger.Entry {
	entry := badger.NewEntry([]byte(key), append([]byte{}, value...))
	if ttl > 0 {
		entry.WithTTL(ttl)
	}
	return entry
}

func copyItemValue(item *badger.Item) ([]byte, error) {
	var value []byte
	err := item.Value(func(val []byte) error {
		value = append([]byte{}, val...)
		return nil
	})
	return value, err
}

func (s *badgerStore) runGC() {
	defer s.gcWg.Done()
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			for {
				select {
				case <-s.stopGC:
					slog.Debug("kvstore: stop gc worker")
					return
				default:
				}
				if err := s.db.RunValueLogGC(0.5); err != nil {
					break
				}
			}
		case <-s.stopGC:
			slog.Debug("kvstore: stop gc worker")
			return
		}
	}
}

// CloseState closes the state store if it has been opened.
func CloseState() {
	badgerMu.RLock()
	instance := activeBadger
	badgerMu.RUnlock()
	if instance == nil {
		return
	}
	instance.close()
}

func (s *badgerStore) close() {
	s.closeMu.Lock()
	if s.closed {
		s.closeMu.Unlock()
		return
	}
	s.closed = true
	close(s.stopGC)
	s.closeMu.Unlock()

	s.gcWg.Wait()
	if err := s.db.Close(); err != nil {
		slog.Error("kvstore: failed to close database", "error", err)
	}

	badgerMu.Lock()
	if activeBadger == s {
		activeBadger = nil
	}
	badgerMu.Unlock()
}

func readBadgerState(keys []string) (map[string][]byte, error) {
	result := make(map[string][]byte, len(keys))
	instance, err := openBadgerOnce()
	if err != nil {
		return nil, err
	}
	err = instance.withDB(func(database *badger.DB) error {
		return database.View(func(txn *badger.Txn) error {
			for _, key := range keys {
				if _, exists := result[key]; exists {
					continue
				}
				item, err := txn.Get([]byte(key))
				if errors.Is(err, badger.ErrKeyNotFound) {
					continue
				}
				if err != nil {
					return err
				}
				value, err := copyItemValue(item)
				if err != nil {
					return err
				}
				result[key] = value
			}
			return nil
		})
	})
	return result, err
}

func updateBadgerState(key string, ttl time.Duration, updater stateUpdater) error {
	instance, err := openBadgerOnce()
	if err != nil {
		return err
	}
	return instance.update(func(database *badger.DB) error {
		return database.Update(func(txn *badger.Txn) error {
			var current []byte
			exists := true
			item, err := txn.Get([]byte(key))
			if err != nil {
				if errors.Is(err, badger.ErrKeyNotFound) {
					exists = false
				} else {
					return err
				}
			} else if current, err = copyItemValue(item); err != nil {
				return err
			}

			action, next, err := updater(current, exists)
			if err != nil {
				return err
			}
			switch action {
			case StateKeep:
				return nil
			case StateSet:
				return txn.SetEntry(newBadgerEntry(key, next, ttl))
			default:
				return fmt.Errorf("kvstore: unknown update action %d", action)
			}
		})
	})
}
