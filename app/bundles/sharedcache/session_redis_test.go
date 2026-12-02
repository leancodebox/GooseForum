package sharedcache

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func redisAuthTestCaches(t *testing.T) (*redisSessionBackend[testSession], *redisSessionBackend[testSession]) {
	t.Helper()
	_, options := redistest.Probe(t)
	namespace := "test:gooseforum:auth-sessions:" + uuid.NewString()
	a := &redisSessionBackend[testSession]{client: redis.NewClient(options), namespace: namespace, adapter: testSessionAdapter}
	b := &redisSessionBackend[testSession]{client: redis.NewClient(options), namespace: namespace, adapter: testSessionAdapter}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := b.client.Del(ctx, namespace).Err(); err != nil {
			t.Error(err)
		}
		_ = a.client.Close()
		_ = b.client.Close()
	})
	return a, b
}

func TestRedisSessionCacheSharedRevocation(t *testing.T) {
	a, b := redisAuthTestCaches(t)
	now := time.Now()
	session := testSession{Id: 1, UserId: 7, ExpiresAt: now.Add(time.Hour), LastSeenAt: now}
	sibling := testSession{Id: 2, UserId: 7, ExpiresAt: now.Add(time.Hour)}
	other := testSession{Id: 3, UserId: 8, ExpiresAt: now.Add(time.Hour)}
	generation := a.generation()
	if !a.store("token", session, now, generation) || !a.store("sibling", sibling, now, generation) || !a.store("other", other, now, generation) {
		t.Fatal("initial cache fill failed")
	}
	before, err := a.client.HPExpireTime(t.Context(), a.namespace, "token:token").Result()
	if err != nil || before[0] <= 0 {
		t.Fatalf("original deadline = %v, %v", before, err)
	}
	newer := session
	newer.ExpiresAt = now.Add(2 * time.Hour)
	newer.LastSeenAt = now.Add(time.Minute)
	b.UpdateTimes("token", newer.Id, newer.ExpiresAt, newer.LastSeenAt)
	a.UpdateTimes("token", session.Id, session.ExpiresAt, session.LastSeenAt)
	got, found := b.getSession("token", now)
	if !found || !got.ExpiresAt.Equal(newer.ExpiresAt) || !got.LastSeenAt.Equal(newer.LastSeenAt) {
		t.Fatalf("cache after renewal = %+v, %t", got, found)
	}
	after, err := b.client.HPExpireTime(t.Context(), b.namespace, "token:token").Result()
	if err != nil || after[0] != before[0] {
		t.Fatalf("renewal changed cache deadline: before=%v after=%v err=%v", before, after, err)
	}
	b.InvalidateUser(session.UserId)
	a.UpdateTimes("sibling", session.Id, newer.ExpiresAt, newer.LastSeenAt)
	for _, key := range []string{"token", "sibling"} {
		if _, found := a.getSession(key, now); found {
			t.Errorf("invalidated session %q remained readable", key)
		}
	}
	if a.store("token", session, now, generation) {
		t.Fatal("old database lookup repopulated the revoked session")
	}
	if _, found := a.getSession("other", now); !found || !a.store("another", other, now, generation) {
		t.Fatal("revocation affected another user's hit or in-flight cache fill")
	}
	if !b.store("token", session, now, b.generation()) {
		t.Fatal("fresh database lookup could not populate Redis")
	}
	if _, found := a.getSession("sibling", now); found {
		t.Fatal("fresh cache fill made the old sibling session readable")
	}
	beforeEviction := a.generation()
	if err := a.client.Del(t.Context(), a.namespace).Err(); err != nil {
		t.Fatal(err)
	}
	b.generation()
	if a.store("old-epoch", other, now, beforeEviction) {
		t.Fatal("lookup from before eviction filled the new cache epoch")
	}
}

func TestRedisSessionCacheRejectsExpiredLookup(t *testing.T) {
	a, b := redisAuthTestCaches(t)
	session := testSession{Id: 1, UserId: 7, ExpiresAt: time.Now().Add(time.Hour)}
	lookup := a.generation()
	b.InvalidateUser(session.UserId)
	// Simulate the lookup deadline and its user's revocation marker expiring
	// while the Store command is delayed in transit.
	now, err := b.client.Time(t.Context()).Result()
	if err != nil {
		t.Fatal(err)
	}
	lookup.redisDeadline = now.UnixMilli()
	if err := b.client.HDel(t.Context(), b.namespace, authUserField(session.UserId)).Err(); err != nil {
		t.Fatal(err)
	}
	if a.store("delayed", session, time.Now(), lookup) {
		t.Fatal("expired lookup repopulated the session cache")
	}
	if !a.store("fresh", session, time.Now(), a.generation()) {
		t.Fatal("fresh lookup could not populate the session cache")
	}
}

func TestSessionCacheLoadsOnRedisConnectionFailure(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	cache := &sessionCache[testSession]{&redisSessionBackend[testSession]{client: client, adapter: testSessionAdapter}}
	now := time.Now()
	want := testSession{Id: 1, UserId: 7, ExpiresAt: now.Add(time.Hour)}
	loads := 0
	got, err := cache.GetOrLoad("token", now, func() (testSession, error) {
		loads++
		return want, nil
	})
	if err != nil || got != want || loads != 1 {
		t.Fatalf("lookup with unavailable Redis returned %+v, %v, loads=%d", got, err, loads)
	}
}
