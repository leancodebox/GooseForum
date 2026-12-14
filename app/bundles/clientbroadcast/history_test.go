package clientbroadcast

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestIdleChannelCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := NewMemory(func(Scope) {}).(memory)
		defer b.Close()
		if err := b.Append(t.Context(), User(1), Messages); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		time.Sleep(11*time.Minute + time.Second)
		synctest.Wait()
		if b.ringStore[UserKind].channels.Metrics().Evictions != 1 {
			t.Fatal("idle channel not reclaimed")
		}
	})
}

func TestPoolIsolation(t *testing.T) {
	store := newRingStore()
	store[UserKind] = newRingPool(1)
	b := memory{ringStore: store, receive: func(Scope) {}}
	testPublicRetention(t, b)
	for id := uint64(1); id <= 2; id++ {
		if err := b.Append(t.Context(), User(id), Messages); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := b.Read(t.Context(), User(1), ""); err != nil || got.Cursor != "0" {
		t.Fatal("personal eviction", got, err)
	}
	for _, scope := range []Scope{Site(), Category(1)} {
		if got, err := b.Read(t.Context(), scope, ""); err != nil || got.Cursor == "0" {
			t.Fatal("public history evicted", scope, got, err)
		}
	}
	data, err := json.Marshal([]Kind{Notifications, Messages})
	if err != nil || string(data) != `["notifications","messages"]` {
		t.Fatal(string(data), err)
	}
}

func testPublicRetention(t *testing.T, b Backend) {
	for _, tc := range []struct {
		scope Scope
		kind  Kind
		size  int
	}{{Site(), PublicTopics, 32}, {Category(1), Reports, 16}} {
		for range tc.size {
			if err := b.Append(t.Context(), tc.scope, tc.kind); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := b.Read(t.Context(), tc.scope, "0"); err != nil || len(got.Changes) != tc.size {
			t.Fatal(got, err)
		}
		if err := b.Append(t.Context(), tc.scope, tc.kind); err != nil {
			t.Fatal(err)
		}
		if got, err := b.Read(t.Context(), tc.scope, "0"); err != nil || !got.Reset {
			t.Fatal(got, err)
		}
	}
}

func TestRingHistory(t *testing.T) {
	b := NewMemory(func(Scope) {})
	defer b.Close()
	testReplay(t, b, b)
	testGlobalReportVersion(t, b, b)
}

func testGlobalReportVersion(t *testing.T, a, b Backend) {
	ctx := t.Context()
	read := func() string {
		head, err := b.globalReportCursor(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return head
	}
	if err := a.Append(ctx, Category(1), Reports); err != nil {
		t.Fatal(err)
	}
	first := read()
	if err := a.Append(ctx, User(1), Messages); err != nil {
		t.Fatal(err)
	}
	if first == "" || read() != first {
		t.Fatal("personal event changed report cursor")
	}
	if err := a.Append(ctx, Category(2), Reports); err != nil {
		t.Fatal(err)
	}
	if read() == first {
		t.Fatal("second category did not advance global cursor")
	}
}
func TestStreamHistory(t *testing.T) {
	_, opts := redistest.Probe(t)
	prefix := uuid.NewString()
	node := func() *redisBackend {
		c := redis.NewClient(opts)
		t.Cleanup(func() { c.Close() })
		return &redisBackend{client: c, topic: prefix}
	}
	a, b := node(), node()
	defer a.client.Del(t.Context(), a.topic+":report-version", a.stream(Category(2)))
	defer a.client.Del(t.Context(), a.stream(User(1)))
	testReplay(t, a, b)
	defer a.client.Del(t.Context(), a.stream(Site()), a.stream(Category(1)))
	testPublicRetention(t, a)
	heads, err := b.categoryHeads(t.Context(), []uint64{2, 1, 3})
	if err != nil || len(heads) != 3 || heads[0] != "" || heads[1] == "" || heads[2] != "" {
		t.Fatalf("category positions: %v, err: %v", heads, err)
	}
	testGlobalReportVersion(t, a, b)
	for scope, ttl := range map[Scope]time.Duration{Site(): -1, Category(1): 30 * time.Minute} {
		got, err := a.client.TTL(t.Context(), a.stream(scope)).Result()
		if err != nil || got > ttl || got < ttl-time.Second {
			t.Fatal(scope, got, err)
		}
	}
	if ttl, err := b.client.TTL(t.Context(), a.stream(User(1))).Result(); err != nil || ttl <= 0 || ttl > 10*time.Minute {
		t.Fatal(ttl, err)
	}
}

func testReplay(t *testing.T, writer, reader Backend) {
	ctx := t.Context()
	const historySize = 8
	user := User(1)
	read := func(after string) Batch {
		b, err := reader.Read(ctx, user, after)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if read("").Cursor != "0" {
		t.Fatal("expected empty channel")
	}
	if err := writer.Append(ctx, user, Messages); err != nil {
		t.Fatal(err)
	}
	first := read("0")
	if len(first.Changes) != 1 || first.Changes[0].Kind != Messages {
		t.Fatal(first)
	}
	var wg sync.WaitGroup
	for range historySize {
		wg.Go(func() {
			if err := writer.Append(ctx, user, Notifications); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	head := read("").Cursor
	for range 2 {
		batch := read(first.Cursor)
		if batch.Reset || len(batch.Changes) != historySize || batch.Cursor != head || batch.Changes[historySize-1].ID != head {
			t.Fatal(batch)
		}
	}
	if !read("0").Reset || !read("invalid").Reset || read(head).Reset || len(read(head).Changes) != 0 {
		t.Fatal("cursor boundary")
	}
	if b, err := reader.Read(ctx, User(2), head); err != nil || !b.Reset || len(b.Changes) > 0 {
		t.Fatal(b, err)
	}
	if err := writer.Append(ctx, user, Messages); err != nil {
		t.Fatal(err)
	}
	if !read(first.Cursor).Reset {
		t.Fatal("expected expired cursor")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reader.Read(cancelled, user, head); err == nil {
		t.Fatal("cancelled read should fail")
	}
}
