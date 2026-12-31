package clientbroadcast

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jellydator/ttlcache/v3"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
)

type historyPolicy struct {
	size int
	ttl  time.Duration
}

var policies = map[ScopeKind]historyPolicy{
	SiteKind:     {32, 0},
	UserKind:     {8, 10 * time.Minute},
	CategoryKind: {16, 30 * time.Minute},
}

type Kind uint8

const (
	Notifications Kind = iota + 1
	Messages
	PublicTopics
	Reports
)

var kindNames = [...]string{Notifications: "notifications", Messages: "messages", PublicTopics: "publicTopics", Reports: "reports"}

func (k Kind) String() string {
	if int(k) >= len(kindNames) {
		return ""
	}
	return kindNames[k]
}

func (k Kind) MarshalText() ([]byte, error) {
	if k.String() == "" {
		return nil, fmt.Errorf("invalid event kind %d", k)
	}
	return []byte(k.String()), nil
}

type Change struct {
	ID   string `json:"id"`
	Kind Kind   `json:"kind"`
}
type Batch struct {
	Cursor  string
	Changes []Change
	Reset   bool
}

func currentBackend() Backend {
	configMu.RLock()
	defer configMu.RUnlock()
	return backend
}

// Record before waking readers. A failed append must not suppress the wake-up.
func Record(scope Scope, kind Kind) {
	if !scope.valid() {
		return
	}
	bus := currentBackend()
	ctx := context.Background()
	// A reader can see the new position before a subscriber is woken.
	invalidateScope(scope)
	if err := bus.Append(ctx, scope, kind); err != nil {
		slog.Warn("append client event", "err", err)
	}
	if err := bus.Publish(ctx, scope); err != nil {
		slog.Warn("publish client event", "err", err)
	}
}

// An empty cursor requests only the position for a new snapshot.
func Read(ctx context.Context, scope Scope, after string) (Batch, error) {
	return currentBackend().Read(ctx, scope, after)
}

type ring struct {
	epoch string
	seq   uint64
	slots []Kind
}
type ringStore map[ScopeKind]*ringPool

type ringPool struct {
	mu            sync.Mutex
	site          *ring
	siteCursor    string
	reportVersion string
	channels      *ttlcache.Cache[Scope, *ring]
}

func newRingStore() ringStore {
	limits := cacheconfig.Current()
	return ringStore{
		SiteKind:     {},
		UserKind:     newRingPool(limits.UserEventChannels),
		CategoryKind: newRingPool(limits.CategoryEventChannels),
	}
}

func newRingPool(capacity uint64) *ringPool {
	return &ringPool{channels: ttlcache.New[Scope, *ring](
		ttlcache.WithCapacity[Scope, *ring](capacity),
		ttlcache.WithDisableTouchOnHit[Scope, *ring](),
	)}
}

// The site has just one non-expiring history shared by every poll.
// Only user and category histories need eviction. Caller holds p.mu.
func (p *ringPool) lookup(scope Scope) *ring {
	if scope.Kind == SiteKind {
		return p.site
	}
	if entry := p.channels.Get(scope); entry != nil {
		return entry.Value()
	}
	return nil
}

func (store ringStore) Append(ctx context.Context, scope Scope, kind Kind) error {
	m := store[scope.Kind]
	if m == nil || !scope.valid() || kind.String() == "" {
		return fmt.Errorf("invalid history append")
	}
	policy := policies[scope.Kind]
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	r := m.lookup(scope)
	if r == nil {
		r = &ring{epoch: uuid.NewString(), slots: make([]Kind, policy.size)}
	}
	r.slots[r.seq%uint64(len(r.slots))] = kind
	r.seq++
	if scope.Kind == SiteKind {
		m.site = r
		m.siteCursor = r.id(r.seq)
		return nil
	}
	m.channels.Set(scope, r, policy.ttl)
	if scope.Kind == CategoryKind {
		m.reportVersion = newReportVersion()
	}
	return nil
}

func (r *ring) id(seq uint64) string { return r.epoch + ":" + strconv.FormatUint(seq, 10) }

func (store ringStore) Read(ctx context.Context, scope Scope, after string) (Batch, error) {
	m := store[scope.Kind]
	if m == nil || !scope.valid() {
		return Batch{}, fmt.Errorf("invalid history scope")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Batch{}, err
	}
	r := m.lookup(scope)
	if r == nil {
		return emptyBatch(after), nil
	}
	b := Batch{Cursor: m.siteCursor}
	if scope.Kind != SiteKind {
		b.Cursor = r.id(r.seq)
	}
	if after == "" || after == b.Cursor {
		return b, nil
	}
	var start uint64
	if after != "0" {
		epoch, n, _ := strings.Cut(after, ":")
		seq, err := strconv.ParseUint(n, 10, 64)
		if err != nil || epoch != r.epoch || seq > r.seq {
			b.Reset = true
			return b, nil
		}
		start = seq
	}
	if r.seq-start > uint64(len(r.slots)) {
		b.Reset = true
		return b, nil
	}
	b.Changes = make([]Change, 0, r.seq-start)
	for i := start; i < r.seq; i++ {
		id := b.Cursor
		if i+1 != r.seq {
			id = r.id(i + 1)
		}
		b.Changes = append(b.Changes, Change{id, r.slots[i%uint64(len(r.slots))]})
	}
	return b, nil
}

func emptyBatch(after string) Batch { return Batch{Cursor: "0", Reset: after != "" && after != "0"} }
