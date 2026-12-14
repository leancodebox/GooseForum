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
	var zero V
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	r.mu.Lock()
	b := r.next
	if b == nil {
		// Count scheduled batches too: never queue timers behind a stalled loader.
		if r.active >= maxBatches {
			r.mu.Unlock()
			return zero, ErrOverloaded
		}
		r.active++
		b = &batch[K, V]{keys: make(map[K]struct{}), done: make(chan struct{})}
		r.next = b
		time.AfterFunc(time.Millisecond, func() { r.flush(b) })
	}
	b.keys[key] = struct{}{}
	if len(b.keys) == maxKeys {
		r.next = nil
	}
	r.mu.Unlock()
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-b.done:
		if b.err != nil {
			return zero, b.err
		}
		return b.values[key], ctx.Err()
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
