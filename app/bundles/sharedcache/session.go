package sharedcache

import (
	"errors"
	"time"
)

const (
	sessionCacheTTL        = 15 * time.Second
	sessionCacheMaxEntries = 10000
	sessionCacheNamespace  = "auth-sessions"
)

var errSessionChanged = errors.New("sharedcache: session invalidated during load")

// SessionMetadata describes the fields needed to cache a session snapshot.
type SessionMetadata struct {
	ID         uint64
	UserID     uint64
	ExpiresAt  time.Time
	LastSeenAt time.Time
}

// SessionCache caches database snapshots and fences lookups across user invalidation.
type SessionCache[T any] interface {
	// GetOrLoad may call load again if an invalidation races with the lookup.
	GetOrLoad(tokenHash string, now time.Time, load func() (T, error)) (T, error)
	// UpdateTimes advances the times of the matching session without extending its cache TTL.
	UpdateTimes(tokenHash string, sessionID uint64, expiresAt, lastSeenAt time.Time)
	InvalidateUser(userID uint64)
}

type sessionGeneration struct {
	epoch         string
	version       uint64
	redisDeadline int64
}

type sessionBackend[T any] interface {
	getSession(string, time.Time) (T, bool)
	generation() sessionGeneration
	// store reports whether the database snapshot is still usable. A backend
	// outage may skip the write. A conflicting invalidation requires a fresh lookup.
	store(string, T, time.Time, sessionGeneration) bool
	UpdateTimes(string, uint64, time.Time, time.Time)
	InvalidateUser(uint64)
}

type sessionCache[T any] struct {
	sessionBackend[T]
}

type sessionAdapter[T any] struct {
	metadata  func(T) SessionMetadata
	withTimes func(T, time.Time, time.Time) T
}

// NewSessionCache uses the configured cache driver. Both callbacks are
// required and must be safe for concurrent use. Values are immutable snapshots,
// and withTimes must return a copy with the new times.
func NewSessionCache[T any](
	metadata func(value T) SessionMetadata,
	withTimes func(value T, expiresAt, lastSeenAt time.Time) T,
) SessionCache[T] {
	if metadata == nil || withTimes == nil {
		panic("sharedcache: session metadata and time callbacks are required")
	}
	adapter := sessionAdapter[T]{metadata: metadata, withTimes: withTimes}
	client, namespace := selectedRedis(sessionCacheNamespace)
	if client != nil {
		return &sessionCache[T]{&redisSessionBackend[T]{client: client, namespace: namespace, adapter: adapter}}
	}
	return &sessionCache[T]{newMemorySessionBackend(adapter)}
}

func (c *sessionCache[T]) GetOrLoad(key string, now time.Time, load func() (T, error)) (T, error) {
	if session, found := c.getSession(key, now); found {
		return session, nil
	}
	var zero T
	for range 2 {
		generation := c.generation()
		session, err := load()
		if err != nil {
			return zero, err
		}
		if c.store(key, session, now, generation) {
			return session, nil
		}
	}
	return zero, errSessionChanged
}

func (a sessionAdapter[T]) updateTimes(value T, id uint64, expiresAt, lastSeenAt time.Time) (T, bool) {
	meta := a.metadata(value)
	if meta.ID != id || (!expiresAt.After(meta.ExpiresAt) && !lastSeenAt.After(meta.LastSeenAt)) {
		return value, false
	}
	if meta.ExpiresAt.After(expiresAt) {
		expiresAt = meta.ExpiresAt
	}
	if meta.LastSeenAt.After(lastSeenAt) {
		lastSeenAt = meta.LastSeenAt
	}
	return a.withTimes(value, expiresAt, lastSeenAt), true
}
