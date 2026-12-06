package sharedcache

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// Cache scopes all operations to one namespace. GetOrLoad calls load at most
// once for each caller.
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
	errLoadChanged = errors.New("cache: entry changed during load")
)

type changeKind string

const (
	preserveDeadline changeKind = "replace"
	newDeadline      changeKind = "set"
	deleteEntry      changeKind = "remove"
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
func Replace[V any](value V) Change[V] { return Change[V]{kind: preserveDeadline, value: value} }

// SetTTL creates or replaces an entry with a new positive TTL.
func SetTTL[V any](value V, ttl time.Duration) Change[V] {
	return Change[V]{kind: newDeadline, value: value, ttl: ttl}
}

// Remove deletes the entry. A missing entry is already removed.
func Remove[V any]() Change[V] { return Change[V]{kind: deleteEntry} }

func (c Change[V]) validate(found bool) error {
	if c.kind == newDeadline && c.ttl <= 0 {
		return ErrInvalidTTL
	}
	if c.kind == preserveDeadline && !found {
		return ErrNotFound
	}
	return nil
}

type cache[V any] struct {
	name    string
	resolve func() (Cache[V], error)
}

// New can be declared before startup. First use validates the deployment choice before binding.
func New[V any](name string, maxEntries uint64) Cache[V] {
	return newCache(name, maxEntries, func(n uint64) Cache[V] { return &memoryBackend[V]{maxEntries: n} })
}

// NewFenced prevents loads started before deletion from restoring a stale value.
func NewFenced[V any](name string, maxEntries uint64) Cache[V] {
	return newCache(name, maxEntries, newFencedMemory[V])
}

func newCache[V any](name string, maxEntries uint64, memory func(uint64) Cache[V]) Cache[V] {
	if strings.TrimSpace(name) == "" || name == stateNamespace {
		panic("sharedcache: invalid cache namespace")
	}
	backend := sync.OnceValue(func() Cache[V] {
		if selection.redis != nil {
			return newRedisBackend[V](selection.redis, selection.prefix, name)
		}
		return memory(maxEntries)
	})
	return &cache[V]{name: name, resolve: func() (Cache[V], error) {
		if err := ConfigureFromPreferences(); err != nil {
			return nil, err
		}
		return backend(), nil
	}}
}

func (c *cache[V]) backend(ctx context.Context) (Cache[V], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.resolve()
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
		return c.writeError("Delete", err)
	}
	return c.writeError("Delete", b.Delete(ctx, key))
}

func (c *cache[V]) DeletePrefix(ctx context.Context, key string) error {
	b, err := c.backend(ctx)
	if err != nil {
		return c.writeError("DeletePrefix", err)
	}
	return c.writeError("DeletePrefix", b.DeletePrefix(ctx, key))
}

func (c *cache[V]) Clear(ctx context.Context) error {
	b, err := c.backend(ctx)
	if err != nil {
		return c.writeError("Clear", err)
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
	return b.GetOrLoad(ctx, key, ttl, load)
}

// loadGroup combines concurrent loads while retaining loader errors and nil values.
type loadGroup[V any] struct{ group singleflight.Group }

func (g *loadGroup[V]) Do(ctx context.Context, key string, load func() (V, error)) (V, error) {
	result, err, _ := g.group.Do(key, func() (any, error) {
		value, err := load()
		return &value, err
	})
	if err != nil {
		return *new(V), err
	}
	if err := ctx.Err(); err != nil {
		return *new(V), err
	}
	return *result.(*V), nil
}
