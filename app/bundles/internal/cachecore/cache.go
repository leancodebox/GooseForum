package cachecore

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Cache scopes all operations to one namespace. GetOrLoad calls load at most
// once. A successful invalidation fences earlier loads, even on a missing key.
type Cache[V any] interface {
	Get(ctx context.Context, key string) (V, bool, error)
	Set(ctx context.Context, key string, value V, ttl time.Duration) error
	Take(ctx context.Context, key string) (V, bool, error)
	GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error)
	Update(ctx context.Context, key string, fn UpdateFunc[V]) error
	Delete(ctx context.Context, key string) error
	DeletePrefix(ctx context.Context, prefix string) error
	Clear(ctx context.Context) error
}

var (
	ErrInvalidTTL  = errors.New("cache: TTL must be positive")
	ErrNotFound    = errors.New("cache: entry does not exist")
	errLoadAborted = errors.New("cache: load did not complete")
	ErrLoadChanged = errors.New("cache: entry changed during load")
)

type changeKind string

// Parts exposes the storage decision to backend implementations.
func Parts[V any](c Change[V]) (changeKind, V, time.Duration) { return c.kind, c.value, c.ttl }

const (
	PreserveDeadline changeKind = "replace"
	NewDeadline      changeKind = "set"
	DeleteEntry      changeKind = "remove"
)

// UpdateFunc may be retried after a conflict. Treat current as immutable and
// return a new value to write. A callback error leaves the entry untouched.
type UpdateFunc[V any] func(V, bool) (Change[V], error)
type Change[V any] struct {
	kind  changeKind
	value V
	ttl   time.Duration
}

// Keep leaves the entry and its deadline unchanged, including on a miss.
func Keep[V any]() Change[V] { return Change[V]{} }

// Replace changes the value without moving the original expiration deadline.
func Replace[V any](value V) Change[V] { return Change[V]{kind: PreserveDeadline, value: value} }

// SetTTL creates or replaces an entry with a new positive TTL.
func SetTTL[V any](value V, ttl time.Duration) Change[V] {
	return Change[V]{kind: NewDeadline, value: value, ttl: ttl}
}

// Remove deletes the entry. A missing entry is already removed.
func Remove[V any]() Change[V] { return Change[V]{kind: DeleteEntry} }

func Validate[V any](c Change[V], found bool) error {
	if c.kind == NewDeadline && c.ttl <= 0 {
		return ErrInvalidTTL
	}
	if c.kind == PreserveDeadline && !found {
		return ErrNotFound
	}
	return nil
}

type Backend[V any] interface {
	Get(context.Context, string) (V, bool, error)
	Set(context.Context, string, V, time.Duration) error
	Take(context.Context, string) (V, bool, error)
	Delete(context.Context, string) error
	DeletePrefix(context.Context, string) error
	Clear(context.Context) error
	Update(context.Context, string, UpdateFunc[V]) error
	BeginLoad(context.Context, string) (V, bool, string, error)
	Fill(context.Context, string, V, time.Duration, string) (V, error)
	ReleaseLoad(string, string)
}

type cache[V any] struct {
	name    string
	resolve func() (Backend[V], error)
	mu      sync.Mutex
	loads   map[string]*pendingLoad[V]
}

func New[V any](name string, backend Backend[V]) Cache[V] {
	return NewLazy(name, func() (Backend[V], error) { return backend, nil })
}

func NewLazy[V any](name string, resolve func() (Backend[V], error)) Cache[V] {
	return &cache[V]{name: name, resolve: resolve}
}

func (c *cache[V]) backend(ctx context.Context) (Backend[V], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.resolve()
}

func NewMemory[V any](capacity uint64) Backend[V] {
	return &memoryBackend[V]{maxEntries: capacity}
}

// Several invalidation callers have value-only business APIs. Keep failed
// writes observable even when their caller cannot propagate the error.
func (c *cache[V]) writeError(op string, err error) error {
	if err != nil {
		slog.Error("cache write failed", "cache", c.name, "operation", op, "err", err)
	}
	return err
}

func (c *cache[V]) Get(ctx context.Context, key string) (V, bool, error) {
	b, err := c.backend(ctx)
	if err != nil {
		return *new(V), false, err
	}
	return b.Get(ctx, key)
}

func (c *cache[V]) Take(ctx context.Context, key string) (V, bool, error) {
	b, err := c.backend(ctx)
	if err != nil {
		return *new(V), false, err
	}
	return b.Take(ctx, key)
}

func (c *cache[V]) Set(ctx context.Context, key string, v V, ttl time.Duration) error {
	if ttl <= 0 {
		return ErrInvalidTTL
	}
	b, err := c.backend(ctx)
	if err != nil {
		return err
	}
	return c.writeError("Set", b.Set(ctx, key, v, ttl))
}

func (c *cache[V]) Delete(ctx context.Context, key string) error {
	b, err := c.backend(ctx)
	if err != nil {
		return err
	}
	return c.writeError("Delete", b.Delete(ctx, key))
}

func (c *cache[V]) DeletePrefix(ctx context.Context, key string) error {
	b, err := c.backend(ctx)
	if err != nil {
		return err
	}
	return c.writeError("DeletePrefix", b.DeletePrefix(ctx, key))
}

func (c *cache[V]) Clear(ctx context.Context) error {
	b, err := c.backend(ctx)
	if err != nil {
		return err
	}
	return c.writeError("Clear", b.Clear(ctx))
}

func (c *cache[V]) Update(ctx context.Context, key string, fn UpdateFunc[V]) error {
	b, err := c.backend(ctx)
	if err != nil {
		return err
	}
	return b.Update(ctx, key, fn)
}

func (c *cache[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	var zero V
	if ttl <= 0 {
		return zero, ErrInvalidTTL
	}
	b, err := c.backend(ctx)
	if err != nil {
		return zero, err
	}
	value, found, token, err := b.BeginLoad(ctx, key)
	if err != nil || found {
		return value, err
	}
	defer b.ReleaseLoad(key, token)
	return c.loadOnce(ctx, token, func() (V, error) {
		if value, found, err := b.Get(ctx, key); err != nil || found {
			return value, err
		}
		value, err := load(ctx)
		if err != nil {
			return zero, err
		}
		if err = ctx.Err(); err != nil {
			return zero, err
		}
		return b.Fill(ctx, key, value, ttl, token)
	})
}

type pendingLoad[V any] struct {
	done  chan struct{}
	value V
	err   error
}

// The loader runs in its caller. Other callers can stop waiting independently.
func (c *cache[V]) loadOnce(ctx context.Context, token string, load func() (V, error)) (V, error) {
	c.mu.Lock()
	if p := c.loads[token]; p != nil {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return *new(V), ctx.Err()
		case <-p.done:
			return p.value, p.err
		}
	}
	if c.loads == nil {
		c.loads = make(map[string]*pendingLoad[V])
	}
	p := &pendingLoad[V]{done: make(chan struct{}), err: errLoadAborted}
	c.loads[token] = p
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.loads, token)
		close(p.done)
		c.mu.Unlock()
	}()
	p.value, p.err = load()
	return p.value, p.err
}
