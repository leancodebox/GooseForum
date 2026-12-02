package sharedcache

import (
	"container/list"
	"sync"
	"time"
)

type memorySessionEntry[T any] struct {
	session T
	until   time.Time
	order   *list.Element
}

type memorySessionBackend[T any] struct {
	adapter        sessionAdapter[T]
	mu             sync.RWMutex
	version        uint64
	entries        map[string]memorySessionEntry[T]
	order          *list.List
	userGeneration map[uint64]uint64
}

func newMemorySessionBackend[T any](adapter sessionAdapter[T]) *memorySessionBackend[T] {
	return &memorySessionBackend[T]{
		adapter:        adapter,
		entries:        make(map[string]memorySessionEntry[T]),
		order:          list.New(),
		userGeneration: make(map[uint64]uint64),
	}
}

func (c *memorySessionBackend[T]) getSession(key string, now time.Time) (T, bool) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || !entry.until.After(now) || !c.adapter.metadata(entry.session).ExpiresAt.After(now) {
		var zero T
		return zero, false
	}
	return entry.session, true
}

func (c *memorySessionBackend[T]) generation() sessionGeneration {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return sessionGeneration{version: c.version}
}

func (c *memorySessionBackend[T]) store(key string, session T, now time.Time, generation sessionGeneration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.userGeneration[c.adapter.metadata(session).UserID] > generation.version {
		return false
	}
	if old, ok := c.entries[key]; ok {
		c.order.Remove(old.order)
	} else if len(c.entries) >= sessionCacheMaxEntries {
		oldest := c.order.Front()
		delete(c.entries, oldest.Value.(string))
		c.order.Remove(oldest)
	}
	c.entries[key] = memorySessionEntry[T]{session: session, until: now.Add(sessionCacheTTL), order: c.order.PushBack(key)}
	return true
}

func (c *memorySessionBackend[T]) UpdateTimes(key string, id uint64, expiresAt, lastSeenAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return
	}
	if session, changed := c.adapter.updateTimes(entry.session, id, expiresAt, lastSeenAt); changed {
		entry.session = session
		c.entries[key] = entry
	}
}

func (c *memorySessionBackend[T]) InvalidateUser(userID uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, entry := range c.entries {
		if c.adapter.metadata(entry.session).UserID == userID {
			c.order.Remove(entry.order)
			delete(c.entries, key)
		}
	}
	c.version++
	c.userGeneration[userID] = c.version
}
