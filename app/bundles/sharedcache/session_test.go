package sharedcache

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

type testSession struct {
	Id         uint64
	UserId     uint64
	ExpiresAt  time.Time
	LastSeenAt time.Time
}

var testSessionAdapter = sessionAdapter[testSession]{
	metadata: func(session testSession) SessionMetadata {
		return SessionMetadata{
			ID:         session.Id,
			UserID:     session.UserId,
			ExpiresAt:  session.ExpiresAt,
			LastSeenAt: session.LastSeenAt,
		}
	},
	withTimes: func(session testSession, expiresAt, lastSeenAt time.Time) testSession {
		session.ExpiresAt = expiresAt
		session.LastSeenAt = lastSeenAt
		return session
	},
}

func TestLocalAuthCacheInvalidationPreventsStaleRefill(t *testing.T) {
	cache := newMemorySessionBackend(testSessionAdapter)
	now := time.Now()
	session := testSession{Id: 1, UserId: 7, ExpiresAt: now.Add(time.Hour)}
	generation := cache.generation()
	cache.InvalidateUser(7)
	if cache.store("token", session, now, generation) {
		t.Fatal("stale lookup repopulated cache")
	}
	if !cache.store("token", session, now, cache.generation()) {
		t.Fatal("fresh lookup not cached")
	}
	if _, ok := cache.getSession("token", now); !ok {
		t.Fatal("fresh session missing")
	}
	cache.InvalidateUser(7)
	if _, ok := cache.getSession("token", now); ok {
		t.Fatal("revoked session remained cached")
	}
	generation = cache.generation()
	cache.InvalidateUser(8)
	if !cache.store("unrelated", session, now, generation) {
		t.Fatal("unrelated user invalidation blocked cache fill")
	}
	if !cache.store("token", session, now, cache.generation()) {
		t.Fatal("fresh lookup not cached")
	}
	if _, ok := cache.getSession("token", now.Add(sessionCacheTTL)); ok {
		t.Fatal("cache entry outlived TTL")
	}
}

func TestLocalAuthCacheEvictsOneEntryAtCapacity(t *testing.T) {
	cache := newMemorySessionBackend(testSessionAdapter)
	now := time.Now()
	for i := 0; i <= sessionCacheMaxEntries; i++ {
		key := fmt.Sprintf("session-%d", i)
		if !cache.store(key, testSession{Id: uint64(i + 1), UserId: 7, ExpiresAt: now.Add(time.Hour)}, now, cache.generation()) {
			t.Fatal("cache insert failed")
		}
	}
	if len(cache.entries) != sessionCacheMaxEntries || cache.order.Len() != sessionCacheMaxEntries {
		t.Fatalf("cache size = %d, order size = %d", len(cache.entries), cache.order.Len())
	}
	if _, ok := cache.getSession("session-0", now); ok {
		t.Fatal("oldest entry was not evicted")
	}
	if _, ok := cache.getSession(fmt.Sprintf("session-%d", sessionCacheMaxEntries), now); !ok {
		t.Fatal("newest entry missing")
	}
}

func TestLocalAuthCacheKeepsNewerSessionTimes(t *testing.T) {
	cache := newMemorySessionBackend(testSessionAdapter)
	now := time.Now()
	session := testSession{Id: 1, UserId: 7, ExpiresAt: now.Add(time.Hour), LastSeenAt: now}
	cache.store("token", session, now, cache.generation())
	newer := session
	newer.ExpiresAt = now.Add(2 * time.Hour)
	newer.LastSeenAt = now.Add(time.Minute)
	cache.UpdateTimes("token", newer.Id, newer.ExpiresAt, newer.LastSeenAt)
	cache.UpdateTimes("token", session.Id, session.ExpiresAt, session.LastSeenAt)
	got, ok := cache.getSession("token", now)
	if !ok || !got.ExpiresAt.Equal(newer.ExpiresAt) || !got.LastSeenAt.Equal(newer.LastSeenAt) {
		t.Fatalf("older snapshot replaced newer session times: %+v", got)
	}
}

func TestSessionCacheReloadsAfterInvalidationDuringLookup(t *testing.T) {
	cache := &sessionCache[testSession]{newMemorySessionBackend(testSessionAdapter)}
	now := time.Now()
	stale := testSession{Id: 1, UserId: 7, ExpiresAt: now.Add(time.Hour)}
	rejected := errors.New("session revoked in database")
	loads := 0
	got, err := cache.GetOrLoad("token", now, func() (testSession, error) {
		loads++
		if loads == 1 {
			cache.InvalidateUser(stale.UserId)
			return stale, nil
		}
		return testSession{}, rejected
	})
	if !errors.Is(err, rejected) || got != (testSession{}) || loads != 2 {
		t.Fatalf("lookup after invalidation returned %+v, %v, loads=%d", got, err, loads)
	}
	if _, found := cache.getSession("token", now); found {
		t.Fatal("rejected session was cached")
	}
}
