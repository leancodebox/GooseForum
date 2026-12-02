package sharedcache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/dgraph-io/badger/v4"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/internal/cachecore"
)

var (
	openBadgerOnce = sync.OnceValues(func() (*badgerStore, error) {
		store, err := openBadger(badgerPath())
		if err == nil {
			closer.BindPriority(closer.PriorityDatabase, store)
		}
		return store, err
	})
	errStateClosed = errors.New("kvstore: closed")
)

const maxWriteConflictRetries = 32

type badgerStore struct {
	db      *badger.DB
	stopGC  chan struct{}
	gcWg    sync.WaitGroup
	closeMu sync.RWMutex
	closed  bool
}

func openBadger(path string) (*badgerStore, error) {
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

	return instance, nil
}

func (s *badgerStore) update(ctx context.Context, fn func(database *badger.DB) error) error {
	var err error
	for attempt := 0; attempt <= maxWriteConflictRetries; attempt++ {
		err = s.withDB(fn)
		if !errors.Is(err, badger.ErrConflict) {
			return err
		}
		// Badger 的读改写事务在并发更新同一 key 时可能冲突，基础层统一短重试。
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Millisecond):
		}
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

func (s *badgerStore) Close() error {
	s.closeMu.Lock()
	if s.closed {
		s.closeMu.Unlock()
		return nil
	}
	s.closed = true
	close(s.stopGC)
	s.closeMu.Unlock()

	s.gcWg.Wait()
	return s.db.Close()
}

func (s *badgerStore) ReadMany(ctx context.Context, keys []string) (map[string][]byte, error) {
	result := make(map[string][]byte, len(keys))
	err := s.withDB(func(database *badger.DB) error {
		return database.View(func(txn *badger.Txn) error {
			for _, key := range keys {
				if err := ctx.Err(); err != nil {
					return err
				}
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

func (s *badgerStore) Update(ctx context.Context, key string, updater UpdateFunc[[]byte]) error {
	return s.update(ctx, func(database *badger.DB) error {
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

			if err := ctx.Err(); err != nil {
				return err
			}
			change, err := updater(current, exists)
			if err != nil {
				return err
			}
			if err = cachecore.Validate(change, exists); err != nil {
				return err
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			kind, value, ttl := cachecore.Parts(change)
			switch kind {
			case cachecore.PreserveDeadline:
				if item.ExpiresAt() == 0 {
					return ErrInvalidTTL
				}
				if item.IsDeletedOrExpired() {
					return ErrNotFound
				}
				entry := badger.NewEntry([]byte(key), value)
				entry.ExpiresAt = item.ExpiresAt()
				return txn.SetEntry(entry)
			case cachecore.NewDeadline:
				return txn.SetEntry(badger.NewEntry([]byte(key), value).WithTTL(ttl))
			case cachecore.DeleteEntry:
				return txn.Delete([]byte(key))
			default:
				return nil
			}
		})
	})
}
