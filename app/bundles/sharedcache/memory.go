package sharedcache

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

type memoryBackend[V any] struct {
	mu         sync.RWMutex
	indexed    uint64
	groups     map[string]map[string]struct{}
	pending    map[string]*operation
	fenced     bool
	loads      loadGroup[*operation, V]
	maxEntries uint64
	once       sync.Once
	cache      *ttlcache.Cache[string, *V]
}

func (b *memoryBackend[V]) init() {
	b.once.Do(func() {
		capacity := b.maxEntries
		if capacity == 0 {
			capacity = cacheconfig.Current().DefaultLocal
		}
		b.cache = ttlcache.New[string, *V](
			ttlcache.WithCapacity[string, *V](capacity),
			ttlcache.WithDisableTouchOnHit[string, *V](),
		)
		b.maxEntries = capacity
		go b.cache.Start()
		closer.RegisterPriority(closer.PriorityCache, func() error {
			b.cache.Stop()
			return nil
		})
	})
}

// Reclaim expired/evicted keys in batches. OnEviction launches a goroutine
// per deletion, including every key removed by a single DeleteGroup.
func (b *memoryBackend[V]) index(key string) {
	if b.groups == nil {
		return
	}
	if b.indexed >= 2*b.maxEntries+uint64(len(b.pending)) {
		for _, keys := range b.groups {
			for k := range keys {
				b.unindexIfIdle(k)
			}
		}
	}
	prefix := groupPrefix(key)
	if b.groups[prefix] == nil {
		b.groups[prefix] = make(map[string]struct{})
	}
	if _, ok := b.groups[prefix][key]; !ok {
		b.indexed++
		b.groups[prefix][key] = struct{}{}
	}
}

func (b *memoryBackend[V]) unindexIfIdle(key string) {
	if b.groups == nil || b.pending[key] != nil || b.cache.Has(key) {
		return
	}
	prefix := groupPrefix(key)
	if _, ok := b.groups[prefix][key]; ok {
		b.indexed--
		delete(b.groups[prefix], key)
	}
	if len(b.groups[prefix]) == 0 {
		delete(b.groups, prefix)
	}
}

// Each active generation lives only as long as its loaders and optimistic
// updates. Removing it invalidates work in progress without waiting for it.
type operation struct {
	users int
}

// Caller holds mu.
func (b *memoryBackend[V]) begin(key string) *operation {
	if b.pending == nil {
		b.pending = make(map[string]*operation)
	}
	op := b.pending[key]
	if op == nil {
		op = &operation{}
		b.pending[key] = op
		b.index(key)
	}
	op.users++
	return op
}

func (b *memoryBackend[V]) end(key string, op *operation) {
	b.mu.Lock()
	defer b.mu.Unlock()
	op.users--
	if op.users == 0 && b.pending[key] == op {
		delete(b.pending, key)
		b.unindexIfIdle(key)
	}
}

func (b *memoryBackend[V]) GetOrLoad(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	if value, found, err := b.Get(ctx, key); found || err != nil {
		return value, err
	}
	b.mu.Lock()
	item := b.cache.Get(key)
	if v, ok := itemValue(item); ok {
		b.mu.Unlock()
		return v, nil
	}
	if b.fenced && item == nil {
		// Set may reuse an expired item. Detach the old flight as well.
		delete(b.pending, key)
		b.cache.Delete(key)
		item = b.cache.Set(key, nil, ttl)
	}
	op := b.begin(key)
	b.mu.Unlock()
	defer b.end(key, op)
	return b.loads.Do(ctx, op, func(ctx context.Context) (V, error) {
		// A waiter may enter singleflight after another caller already finished.
		if value, found, err := b.Get(ctx, key); found || err != nil {
			return value, err
		}
		value, err := load(ctx)
		if err != nil {
			return *new(V), err
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if err := ctx.Err(); err != nil {
			return *new(V), err
		}
		if b.pending[key] != op || (b.fenced && b.cache.Get(key) != item) {
			return *new(V), errLoadChanged
		}
		delete(b.pending, key)
		b.cache.Set(key, &value, ttl)
		return value, nil
	})
}

// A nil pointer is a reservation, distinct from a cached nil value.
func itemValue[V any](item *ttlcache.Item[string, *V]) (V, bool) {
	if item != nil {
		if v := item.Value(); v != nil {
			return *v, true
		}
	}
	return *new(V), false
}

func (b *memoryBackend[V]) Get(_ context.Context, key string) (V, bool, error) {
	b.init()
	b.mu.RLock()
	defer b.mu.RUnlock()
	v, ok := itemValue(b.cache.Get(key))
	return v, ok, nil
}

func (b *memoryBackend[V]) Set(_ context.Context, key string, v V, ttl time.Duration) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, key)
	b.index(key)
	b.cache.Set(key, &v, ttl)
	return nil
}

func (b *memoryBackend[V]) Take(_ context.Context, key string) (V, bool, error) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.pending, key)
	defer b.unindexIfIdle(key)
	item, _ := b.cache.GetAndDelete(key)
	v, ok := itemValue(item)
	return v, ok, nil
}

func (b *memoryBackend[V]) Delete(ctx context.Context, key string) error {
	_, _, err := b.Take(ctx, key)
	return err
}

func (b *memoryBackend[V]) Clear(_ context.Context) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	clear(b.pending)
	clear(b.groups)
	b.indexed = 0
	b.cache.DeleteAll()
	return nil
}

func (b *memoryBackend[V]) deleteGroup(_ context.Context, prefix string) error {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	keys := b.groups[prefix]
	if len(keys) == 0 {
		return nil
	}
	b.indexed -= uint64(len(keys))
	for key := range keys {
		delete(b.pending, key)
		b.cache.Delete(key)
	}
	delete(b.groups, prefix)
	return nil
}

func (b *memoryBackend[V]) Update(ctx context.Context, key string, fn UpdateFunc[V]) error {
	b.init()
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	for range updateAttempts {
		if err := ctx.Err(); err != nil {
			return err
		}
		retry, err := b.tryUpdate(ctx, key, fn)
		if !retry {
			return err
		}
		runtime.Gosched()
	}
	return ErrConflict
}

func (b *memoryBackend[V]) tryUpdate(ctx context.Context, key string, fn UpdateFunc[V]) (bool, error) {
	b.mu.Lock()
	op := b.begin(key)
	item := b.cache.Get(key)
	v, found := itemValue(item)
	b.mu.Unlock()
	defer b.end(key, op)

	change, err := fn(v, found)
	if err != nil {
		return false, err
	}
	if err = change.validate(found); err != nil {
		return false, err
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if err = ctx.Err(); err != nil {
		return false, err
	}
	current := b.cache.Get(key)
	if b.pending[key] != op || current != item {
		return true, nil
	}
	if change.kind == "" && (found || !b.fenced) {
		return false, nil
	}
	delete(b.pending, key)
	defer b.unindexIfIdle(key)
	switch change.kind {
	case preserveDeadline:
		*item.Value() = change.value
	case newDeadline:
		b.cache.Set(key, &change.value, change.ttl)
	case deleteEntry:
		b.cache.Delete(key)
	default:
		if item != nil {
			b.cache.Delete(key)
		}
	}
	return false, nil
}
