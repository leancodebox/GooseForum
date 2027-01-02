package iplocationservice

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/iplocation"
	paniclog "github.com/leancodebox/GooseForum/app/bundles/recovery"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

// The runtime holds one reference until a replacement is published.
// Lookups release their own references without taking the runtime lock.
type reader struct {
	iplocation.Provider
	refs atomic.Int64
}

func (p *reader) release() {
	if p != nil && p.refs.Add(-1) == 0 {
		p.Close()
	}
}

type runtime struct {
	mu      sync.RWMutex
	active  *reader
	status  Status
	enabled atomic.Bool
}

var live = runtime{status: Status{State: "off"}}
var refresh = make(chan struct{}, 1)

func init() {
	hotdataserve.OnPageConfigChange(func(context.Context) error {
		cfg, _, err := settings()
		live.configure(cfg, err)
		return nil
	}, pageConfig.IPLocationSettings)
}

func Start(ctx context.Context) {
	go func() {
		defer paniclog.Recover("ip_location_loader")
		defer live.configure(pageConfig.IPLocationConfig{}, nil)
		for {
			select {
			case <-ctx.Done():
				return
			case <-refresh:
				live.reload(ctx)
			}
		}
	}()
	go func() {
		defer paniclog.Recover("ip_location_audit")
		for {
			select {
			case <-ctx.Done():
				return
			case event := <-pending:
				supplement(ctx, event)
			}
		}
	}()
}

// Disable immediately, even when a previous revision is still loading.
func (r *runtime) configure(cfg pageConfig.IPLocationConfig, err error) {
	r.mu.Lock()
	var old *reader
	r.status.IPLocationConfig = cfg
	switch {
	case err != nil:
		r.status.State = "error"
	case cfg.Provider == "":
		old = r.swap(nil, "", "off")
	default:
		r.status.State = "loading"
		select {
		case refresh <- struct{}{}:
		default:
		}
	}
	r.mu.Unlock()
	old.release()
}

func (r *runtime) reload(parent context.Context) {
	r.mu.RLock()
	status := r.status
	r.mu.RUnlock()
	if status.State != "loading" {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	next, err := open(ctx, status.IPLocationConfig, nil, false)
	r.mu.Lock()
	if r.status.State != "loading" || r.status.Revision != status.Revision || parent.Err() != nil {
		r.mu.Unlock()
		if next != nil {
			next.Close()
		}
		return
	}
	if err != nil {
		r.status.State = "error"
		r.mu.Unlock()
		slog.Warn("IP database load failed", "error", err)
		return
	}
	old := r.swap(next, status.Revision, "ready")
	r.mu.Unlock()
	old.release()
}

// Caller holds mu and releases the retired reader after unlocking.
func (r *runtime) swap(p iplocation.Provider, rev, state string) *reader {
	old := r.active
	r.active = nil
	if p != nil {
		r.active = &reader{Provider: p}
		r.active.refs.Store(1)
	}
	r.status.ActiveRevision, r.status.State = rev, state
	r.enabled.Store(p != nil)
	return old
}

func (r *runtime) lookup(ctx context.Context, raw string) (*iplocation.Location, error) {
	ip, ok := iplocation.PublicIP(raw)
	if !ok {
		return nil, nil
	}
	r.mu.RLock()
	p := r.active
	if p != nil {
		p.refs.Add(1)
	}
	r.mu.RUnlock()
	if p == nil {
		return nil, nil
	}
	defer p.release()
	return p.Lookup(ctx, ip)
}

func Lookup(ctx context.Context, ip string) *iplocation.Location {
	if !live.enabled.Load() {
		return nil
	}
	result, _ := live.lookup(ctx, ip)
	return result
}

type locationRequest struct {
	id uint64
	ip string
}

// A bounded, best-effort queue: never put the audit record itself on this queue.
var pending = make(chan locationRequest, 256)

func Enqueue(id uint64, ip string) {
	if !live.enabled.Load() || id == 0 {
		return
	}
	if _, ok := iplocation.PublicIP(ip); !ok {
		return
	}
	select {
	case pending <- locationRequest{id, ip}:
	default:
	}
}

func supplement(ctx context.Context, event locationRequest) {
	defer paniclog.Recover("ip_location_update")
	loc := Lookup(ctx, event.ip)
	if loc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := authsessions.SetLogLocation(ctx, event.id, event.ip, loc); err != nil {
		slog.Warn("IP location update failed", "id", event.id, "error", err)
	}
}
