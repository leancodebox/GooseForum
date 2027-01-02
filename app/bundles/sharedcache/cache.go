package sharedcache

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Cached values (including slices, pointers and maps) are immutable after publication.
type entries[V any] interface {
	Get(ctx context.Context, key string) (V, bool, error)
	Set(ctx context.Context, key string, value V, ttl time.Duration) error
	Take(ctx context.Context, key string) (V, bool, error)
	GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error)
	Update(ctx context.Context, key string, fn UpdateFunc[V]) error
	Delete(ctx context.Context, key string) error
}

// Cache supports invalidating a whole namespace. GroupedCache instead
// invalidates a single group of keys sharing a "group:" prefix.
type Cache[V any] interface {
	entries[V]
	Clear(ctx context.Context) error
}

type GroupedCache[V any] interface {
	entries[V]
	DeleteGroup(context.Context, string) error
}

type backend[V any] interface {
	Cache[V]
	deleteGroup(context.Context, string) error
}

const updateAttempts = 16
const updateTimeout = 2 * time.Second

var (
	ErrConflict    = errors.New("cache: update conflict")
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
	grouped bool
	resolve func() (backend[V], error)
}

// NewLocal always uses an independent memory backend.
func NewLocal[V any](name string, capacity uint64) Cache[V] {
	b := &memoryBackend[V]{maxEntries: capacity}
	return &cache[V]{name: name, resolve: func() (backend[V], error) { return b, nil }}
}

// NewLocalFenced keeps invalidation local, including while a load is in flight.
func NewLocalFenced[V any](name string, capacity uint64) Cache[V] {
	b := &memoryBackend[V]{maxEntries: capacity, fenced: true}
	return &cache[V]{name: name, resolve: func() (backend[V], error) { return b, nil }}
}

// GrantCache only reuses authorizations when every writer invalidates this
// process synchronously. A missed broadcast must never extend a grant.
type GrantCache[V any] struct{ local memoryBackend[V] }

func NewGrant[V any](capacity uint64) *GrantCache[V] {
	return &GrantCache[V]{local: memoryBackend[V]{maxEntries: capacity, fenced: true}}
}

func (g *GrantCache[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	if !SingleInstance() {
		return load(ctx)
	}
	return g.local.GetOrLoad(ctx, key, ttl, load)
}

func (g *GrantCache[V]) Delete(ctx context.Context, key string) error {
	if !SingleInstance() {
		return nil
	}
	return g.local.Delete(ctx, key)
}

type mode int

const (
	ordinary mode = iota
	grouped
	fenced
)

func New[V any](name string, capacity uint64) Cache[V] { return newCache[V](name, capacity, ordinary) }
func NewGrouped[V any](name string, capacity uint64) GroupedCache[V] {
	return newCache[V](name, capacity, grouped)
}

func groupPrefix(key string) string {
	if i := strings.IndexByte(key, ':'); i > 0 {
		return key[:i+1]
	}
	return ""
}

func (c *cache[V]) DeleteGroup(ctx context.Context, prefix string) error {
	if !c.grouped || prefix == "" || groupPrefix(prefix) != prefix {
		return errors.New("invalid cache group")
	}
	b, err := c.backend(ctx, prefix)
	if err != nil {
		return c.writeError("DeleteGroup", err)
	}
	return c.writeError("DeleteGroup", b.deleteGroup(ctx, prefix))
}

// NewFenced additionally reserves capacity during a load and rejects fills
// after eviction or expiration of the reservation.
func NewFenced[V any](name string, maxEntries uint64) Cache[V] {
	return newCache[V](name, maxEntries, fenced)
}

func newCache[V any](name string, maxEntries uint64, policy mode) *cache[V] {
	if strings.TrimSpace(name) == "" || name == stateNamespace {
		panic("sharedcache: invalid cache namespace")
	}
	resolve := sync.OnceValue(func() backend[V] {
		if selection.redis != nil {
			b := newRedisBackend[V](selection.redis, selection.prefix, name)
			b.policy = policy
			return b
		}
		b := &memoryBackend[V]{maxEntries: maxEntries, fenced: policy == fenced}
		if policy == grouped {
			b.groups = make(map[string]map[string]struct{})
		}
		return b
	})
	return &cache[V]{name: name, grouped: policy == grouped, resolve: func() (backend[V], error) {
		if err := ConfigureFromPreferences(); err != nil {
			return nil, err
		}
		return resolve(), nil
	}}
}

func (c *cache[V]) backend(ctx context.Context, key string) (backend[V], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.grouped && groupPrefix(key) == "" {
		return nil, errors.New("invalid grouped cache key")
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
	b, err := c.backend(ctx, key)
	if err != nil {
		return *new(V), false, err
	}
	return b.Get(ctx, key)
}

func (c *cache[V]) Take(ctx context.Context, key string) (V, bool, error) {
	b, err := c.backend(ctx, key)
	if err != nil {
		return *new(V), false, err
	}
	return b.Take(ctx, key)
}

func (c *cache[V]) Set(ctx context.Context, key string, v V, ttl time.Duration) error {
	if ttl <= 0 {
		return ErrInvalidTTL
	}
	b, err := c.backend(ctx, key)
	if err != nil {
		return err
	}
	return c.writeError("Set", b.Set(ctx, key, v, ttl))
}

func (c *cache[V]) Delete(ctx context.Context, key string) error {
	b, err := c.backend(ctx, key)
	if err != nil {
		return c.writeError("Delete", err)
	}
	return c.writeError("Delete", b.Delete(ctx, key))
}

func (c *cache[V]) Clear(ctx context.Context) error {
	b, err := c.backend(ctx, "")
	if err != nil {
		return c.writeError("Clear", err)
	}
	return c.writeError("Clear", b.Clear(ctx))
}

func (c *cache[V]) Update(ctx context.Context, key string, fn UpdateFunc[V]) error {
	b, err := c.backend(ctx, key)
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
	b, err := c.backend(ctx, key)
	if err != nil {
		return zero, err
	}
	return b.GetOrLoad(ctx, key, ttl, load)
}

// Run the leader synchronously (including panic propagation). Waiters may
// detach without cancelling the leader or keeping a goroutine per waiter.
type loadGroup[K comparable, V any] struct{ active sync.Map }
type flight[V any] struct {
	done      chan struct{}
	value     V
	err       error
	cancelled bool
}

func newFlight[V any]() *flight[V] {
	return &flight[V]{done: make(chan struct{}), err: errLoadChanged}
}

// The caller detaches the flight before closing done, including on panic.
func (f *flight[V]) run(ctx context.Context, load func(context.Context) (V, error)) (V, error) {
	f.value, f.err = load(context.WithValue(ctx, f, true))
	f.cancelled = ctx.Err() != nil && errors.Is(f.err, ctx.Err())
	return f.value, f.err
}

// Only a live waiter may take over a cancelled load.
func (f *flight[V]) wait(ctx context.Context) (V, error, bool) {
	select {
	case <-ctx.Done():
		return *new(V), ctx.Err(), false
	case <-f.done:
		if err := ctx.Err(); err != nil {
			return *new(V), err, false
		}
		return f.value, f.err, f.cancelled
	}
}

func (g *loadGroup[K, V]) Do(ctx context.Context, key K, load func(context.Context) (V, error)) (V, error) {
	for attempt := 0; ; attempt++ {
		f := newFlight[V]()
		existing, ok := g.active.LoadOrStore(key, f)
		if !ok {
			defer close(f.done)
			defer g.active.Delete(key)
			return f.run(ctx, load)
		}
		other := existing.(*flight[V])
		if ctx.Value(other) != nil {
			return load(ctx)
		}
		v, err, cancelled := other.wait(ctx)
		if !cancelled || attempt != 0 {
			return v, err
		}
	}
}
