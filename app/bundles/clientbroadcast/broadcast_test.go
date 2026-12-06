package clientbroadcast

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/connect/redisconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func TestMemoryDelivery(t *testing.T) {
	var got []Scope
	b := NewMemory(func(id Scope) { got = append(got, id) })
	defer b.Close()
	if err := b.Publish(t.Context(), User(7)); err != nil || len(got) != 1 || got[0] != User(7) {
		t.Fatalf("delivery %v: %v", got, err)
	}
}

func TestRedisDelivery(t *testing.T) {
	_, opts := redistest.Probe(t)
	prefix := uuid.NewString()
	start := func(namespace string) (Backend, chan Scope) {
		inbox := make(chan Scope, 8)
		client := redis.NewClient(opts)
		t.Cleanup(func() { _ = client.Close() })
		bus, err := openRedis(client, namespace, func(id Scope) { inbox <- id })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := bus.Close(); err != nil {
				t.Error(err)
			}
		})
		return bus, inbox
	}
	a, one := start(prefix)
	b, two := start(prefix)
	other, _ := start(prefix + "-other")
	send := func(bus Backend, id Scope) {
		if err := bus.Publish(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	want := func(ch chan Scope, id Scope) {
		t.Helper()
		select {
		case got := <-ch:
			if got != id {
				t.Fatalf("got %v want %v", got, id)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing broadcast")
		}
	}
	send(other, User(1))
	send(a, Site())
	want(one, Site())
	want(two, Site())
	send(b, Category(3))
	want(two, Category(3))
	want(one, Category(3))
}

func TestOpenBorrowsConfiguredPool(t *testing.T) {
	rawURL, _ := redistest.Probe(t)
	set := func(key, value string) {
		var previous any
		if preferences.IsSet(key) {
			previous = preferences.GetString(key)
		}
		preferences.Set(key, value)
		t.Cleanup(func() { preferences.Set(key, previous) })
	}
	set("cache.driver", "redis")
	set("broadcast.driver", "mem") // Legacy settings do not override the global driver.
	set("cache.redis.url", rawURL)
	set("broadcast.redis.url", "obsolete-setting-must-be-ignored")
	prefix := fmt.Sprintf("test-client-broadcast-%d", os.Getpid())
	set("cache.redis.prefix", prefix)
	conn, err := redisconnect.Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	bus, err := Open(func(Scope) {})
	if err != nil {
		t.Fatal(err)
	}
	backend := bus.(*redisBackend)
	if err := bus.Close(); err != nil {
		t.Fatal(err)
	}
	if backend.client != conn.Client {
		t.Fatal("event bus did not inherit the cache Redis pool")
	}
	wantTopic := fmt.Sprintf("gooseforum:broadcast:v1:%d:%s:%d:changes", len(prefix), prefix, conn.Client.Options().DB)
	if backend.topic != wantTopic {
		t.Fatalf("broadcast channel = %q, want %q", backend.topic, wantTopic)
	}
	if err := conn.Client.Ping(t.Context()).Err(); err != nil {
		t.Fatalf("stopping the event subscription closed the shared client: %v", err)
	}
}

func TestScopeRouting(t *testing.T) {
	guest, leaveGuest := Subscribe(Site())
	defer leaveGuest()
	moderator, leaveModerator := Subscribe(Site(), Category(7), User(2))
	defer leaveModerator()
	global, leaveGlobal := Subscribe(AllCategories())
	defer leaveGlobal()
	expect := func(ch <-chan struct{}, want bool) {
		t.Helper()
		select {
		case <-ch:
			if !want {
				t.Fatal("unexpected wake")
			}
		default:
			if want {
				t.Fatal("missing wake")
			}
		}
	}
	deliver(Category(7))
	expect(moderator, true)
	expect(global, true)
	expect(guest, false)
	deliver(Category(8))
	expect(moderator, false)
	expect(global, true)
	deliver(Site())
	expect(moderator, true)
	expect(guest, true)
	expect(global, false)
}

func TestRedisListenerContinuesAfterReceiverPanic(t *testing.T) {
	var received []Scope
	b := redisBackend{done: make(chan struct{}), receive: func(scope Scope) {
		received = append(received, scope)
		if scope == User(1) {
			panic("test receiver failure")
		}
	}}
	messages := make(chan *redis.Message, 2)
	messages <- &redis.Message{Payload: `{"origin":"other","scope":{"kind":"user","id":1}}`}
	messages <- &redis.Message{Payload: `{"origin":"other","scope":{"kind":"site"}}`}
	close(messages)
	b.listen(messages)
	if !slices.Equal(received, []Scope{User(1), Site()}) {
		t.Fatalf("delivered scopes after panic: %v", received)
	}
}
