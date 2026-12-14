package clientbroadcast

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
)

type ScopeKind string

const (
	SiteKind     ScopeKind = "site"
	UserKind     ScopeKind = "user"
	CategoryKind ScopeKind = "category"
)

type Scope struct {
	Kind ScopeKind `json:"kind"`
	ID   uint64    `json:"id,omitempty"`
}

func Site() Scope              { return Scope{Kind: SiteKind} }
func User(id uint64) Scope     { return Scope{Kind: UserKind, ID: id} }
func Category(id uint64) Scope { return Scope{Kind: CategoryKind, ID: id} }

// AllCategories wakes on any category change. Consumers recheck authorization before delivery.
func AllCategories() Scope { return Category(0) }
func (s Scope) valid() bool {
	switch s.Kind {
	case SiteKind:
		return s.ID == 0
	case UserKind, CategoryKind:
		return s.ID != 0
	}
	return false
}

var configMu sync.RWMutex

// The pre-start fallback needs no cleanup worker.
var backend Backend = memory{ringStore: newRingStore(), receive: deliver}

type scopeReaders struct {
	channels map[chan struct{}]struct{}
	peak     int
}

var subscriptions struct {
	sync.Mutex
	byScope map[Scope]scopeReaders
	peak    int
}

var siteSignal = struct {
	sync.RWMutex
	next chan struct{}
}{next: make(chan struct{})}

// SiteChanged closes on the next site broadcast. Capture it before reading
// current state and obtain a fresh channel before the next check.
func SiteChanged() <-chan struct{} {
	siteSignal.RLock()
	defer siteSignal.RUnlock()
	return siteSignal.next
}

// RegisterInvalidator is called by domain packages during initialization.
var invalidators = make(map[ScopeKind]func(uint64))

func RegisterInvalidator(kind ScopeKind, fn func(uint64)) {
	configMu.Lock()
	defer configMu.Unlock()
	if _, exists := invalidators[kind]; exists {
		panic("clientbroadcast: duplicate invalidator for " + string(kind))
	}
	invalidators[kind] = fn
}

func Start() error {
	bus, err := Open(deliver)
	if err != nil {
		return err
	}
	configMu.Lock()
	backend = bus
	configMu.Unlock()
	closer.BindPriority(closer.PriorityProducer, bus)
	return nil
}

func Publish(scope Scope) {
	if !scope.valid() {
		return
	}
	invalidateScope(scope)
	configMu.RLock()
	bus := backend
	configMu.RUnlock()
	if err := bus.Publish(context.Background(), scope); err != nil {
		slog.Warn("client broadcast failed", "scope", scope.Kind, "err", err)
	}
}

func Subscribe(scopes ...Scope) (<-chan struct{}, func()) {
	if len(scopes) == 0 {
		return nil, func() {}
	}
	scopes = slices.Clone(scopes) // Own the keys used for removal, even if the caller reuses its slice.
	wake := make(chan struct{}, 1)
	subscriptions.Lock()
	if subscriptions.byScope == nil {
		subscriptions.byScope = make(map[Scope]scopeReaders)
	}
	for _, scope := range scopes {
		readers := subscriptions.byScope[scope]
		if readers.channels == nil {
			readers.channels = make(map[chan struct{}]struct{})
		}
		readers.channels[wake] = struct{}{}
		readers.peak = max(readers.peak, len(readers.channels))
		subscriptions.byScope[scope] = readers
	}
	subscriptions.peak = max(subscriptions.peak, len(subscriptions.byScope))
	subscriptions.Unlock()
	return wake, func() {
		subscriptions.Lock()
		defer subscriptions.Unlock()
		for _, scope := range scopes {
			readers := subscriptions.byScope[scope]
			delete(readers.channels, wake)
			if len(readers.channels) == 0 {
				delete(subscriptions.byScope, scope)
			} else {
				readers.channels, readers.peak = compactSubscriptions(readers.channels, readers.peak)
				subscriptions.byScope[scope] = readers
			}
		}
		subscriptions.byScope, subscriptions.peak = compactSubscriptions(subscriptions.byScope, subscriptions.peak)
	}
}

// Rebuild only after a large drop. The new peak prevents repeated copies
// while the number of subscriptions fluctuates near the same level.
const minCompactionPeak = 256

func compactSubscriptions[K comparable, V any](entries map[K]V, peak int) (map[K]V, int) {
	size := len(entries)
	if size == 0 {
		return nil, 0
	}
	if peak < minCompactionPeak || size > peak/4 {
		return entries, peak
	}
	smaller := make(map[K]V, size)
	maps.Copy(smaller, entries)
	return smaller, size
}

func invalidateScope(scope Scope) {
	configMu.RLock()
	invalidate := invalidators[scope.Kind]
	configMu.RUnlock()
	if invalidate != nil {
		invalidate(scope.ID)
	}
}

func deliver(scope Scope) {
	if scope.Kind == SiteKind {
		siteSignal.Lock()
		previous := siteSignal.next
		siteSignal.next = make(chan struct{})
		siteSignal.Unlock()
		close(previous)
	}
	subscriptions.Lock()
	defer subscriptions.Unlock()
	wakeScope(scope)
	if scope.Kind == CategoryKind {
		wakeScope(AllCategories())
	}
}

func wakeScope(scope Scope) {
	for ch := range subscriptions.byScope[scope].channels {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
