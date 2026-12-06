package clientbroadcast

import (
	"context"
	"log/slog"
	"sync"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
)

type Scope struct {
	Kind string `json:"kind"`
	ID   uint64 `json:"id,omitempty"`
}

func Site() Scope              { return Scope{Kind: "site"} }
func User(id uint64) Scope     { return Scope{Kind: "user", ID: id} }
func Category(id uint64) Scope { return Scope{Kind: "category", ID: id} }

// AllCategories is a local subscription for globally authorized moderators.
func AllCategories() Scope { return Category(0) }
func (s Scope) valid() bool {
	switch s.Kind {
	case "site":
		return s.ID == 0
	case "user", "category":
		return s.ID != 0
	}
	return false
}

var backend = NewMemory(deliver)
var subscriptions = struct {
	sync.Mutex
	byScope map[Scope]map[chan struct{}]struct{}
}{byScope: make(map[Scope]map[chan struct{}]struct{})}

// RegisterInvalidator is called by domain packages during initialization.
var invalidators = make(map[string]func(uint64))

func RegisterInvalidator(kind string, fn func(uint64)) { invalidators[kind] = fn }

func Start() error {
	bus, err := Open(deliver)
	if err != nil {
		return err
	}
	backend = bus
	closer.BindPriority(closer.PriorityProducer, bus)
	return nil
}

func Publish(scope Scope) {
	if !scope.valid() {
		return
	}
	if err := backend.Publish(context.Background(), scope); err != nil {
		slog.Warn("client broadcast failed", "scope", scope.Kind, "err", err)
	}
}

func Subscribe(scopes ...Scope) (<-chan struct{}, func()) {
	wake := make(chan struct{}, 1)
	subscriptions.Lock()
	for _, scope := range scopes {
		readers := subscriptions.byScope[scope]
		if readers == nil {
			readers = make(map[chan struct{}]struct{})
			subscriptions.byScope[scope] = readers
		}
		readers[wake] = struct{}{}
	}
	subscriptions.Unlock()
	return wake, func() {
		subscriptions.Lock()
		defer subscriptions.Unlock()
		for _, scope := range scopes {
			readers := subscriptions.byScope[scope]
			delete(readers, wake)
			if len(readers) == 0 {
				delete(subscriptions.byScope, scope)
			}
		}
	}
}

func deliver(scope Scope) {
	if invalidate := invalidators[scope.Kind]; invalidate != nil {
		invalidate(scope.ID)
	}
	subscriptions.Lock()
	defer subscriptions.Unlock()
	wakeScope(scope)
	if scope.Kind == "category" {
		wakeScope(AllCategories())
	}
}

func wakeScope(scope Scope) {
	for ch := range subscriptions.byScope[scope] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
