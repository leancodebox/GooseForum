// Package batchread combines concurrent database reads without caching results.
package batchread

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

const (
	maxKeys    = 128
	maxBatches = 32
)

var (
	ErrOverloaded = errors.New("batch reader overloaded")
	ErrLoadPanic  = errors.New("batch loader panicked")
)

type Reader[K comparable, V any] struct {
	load   func(context.Context, []K) (map[K]V, error)
	mu     sync.Mutex
	next   *batch[K, V]
	active int
}

type batch[K comparable, V any] struct {
	keys   map[K]struct{}
	done   chan struct{}
	values map[K]V
	err    error
}

func New[K comparable, V any](load func(context.Context, []K) (map[K]V, error)) *Reader[K, V] {
	return &Reader[K, V]{load: load}
}

func (r *Reader[K, V]) Get(ctx context.Context, key K) (V, error) {
	rows, err := r.read(ctx, []K{key})
	return rows[key], err
}

// GetMany admits all keys to the same database snapshot. Return only
// requested entries, even when other requests joined the batch.
func (r *Reader[K, V]) GetMany(ctx context.Context, keys []K) (map[K]V, error) {
	if len(keys) == 0 {
		return map[K]V{}, nil
	}
	rows, err := r.read(ctx, keys)
	if err != nil {
		return nil, err
	}
	result := make(map[K]V, len(keys))
	for _, key := range keys {
		if v, ok := rows[key]; ok {
			result[key] = v
		}
	}
	return result, nil
}

func (r *Reader[K, V]) read(ctx context.Context, keys []K) (map[K]V, error) {
	if len(keys) > maxKeys {
		return nil, ErrOverloaded
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	b := r.next
	if b == nil || len(b.keys)+len(keys) > maxKeys {
		// Count scheduled batches too: never queue timers behind a stalled loader.
		if r.active >= maxBatches {
			r.mu.Unlock()
			return nil, ErrOverloaded
		}
		r.active++
		b = &batch[K, V]{keys: make(map[K]struct{}), done: make(chan struct{})}
		r.next = b
		time.AfterFunc(time.Millisecond, func() { r.flush(b) })
	}
	for _, key := range keys {
		b.keys[key] = struct{}{}
	}
	if len(b.keys) == maxKeys {
		r.next = nil
	}
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-b.done:
		if b.err != nil {
			return nil, b.err
		}
		return b.values, ctx.Err()
	}
}

func (r *Reader[K, V]) flush(b *batch[K, V]) {
	// Seal membership before taking the database snapshot. A later request
	// must never join a read that started before a revocation committed.
	r.mu.Lock()
	if r.next == b {
		r.next = nil
	}
	r.mu.Unlock()
	defer func() {
		if recovered := recover(); recovered != nil {
			b.err = ErrLoadPanic
			slog.Error("batch loader panicked", "stack", string(debug.Stack()))
		}
		r.mu.Lock()
		r.active--
		r.mu.Unlock()
		close(b.done)
	}()
	keys := make([]K, 0, len(b.keys))
	for key := range b.keys {
		keys = append(keys, key)
	}
	// One disconnected caller must not cancel the other callers' query.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b.values, b.err = r.load(ctx, keys)
}
