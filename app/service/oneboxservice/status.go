package oneboxservice

import (
	"context"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

type counts struct {
	Lookups   int `json:"lookups"`
	Hits      int `json:"hits"`
	Fetches   int `json:"fetches"`
	Successes int `json:"successes"`
	Limited   int `json:"limited"`
}

func (c *counts) merge(v counts) {
	c.Lookups += v.Lookups
	c.Hits += v.Hits
	c.Fetches += v.Fetches
	c.Successes += v.Successes
	c.Limited += v.Limited
}

// Keep hit/miss telemetry off the shared cache's hot path.
type counters struct {
	sync.Mutex
	buckets [60]struct {
		second int64
		counts
	}
}

var metrics counters

func (m *counters) add(v counts) {
	now := time.Now().Unix()
	m.Lock()
	defer m.Unlock()
	bucket := &m.buckets[now%60]
	if bucket.second != now {
		bucket.second = now
		bucket.counts = counts{}
	}
	bucket.merge(v)
}

func (m *counters) sum(now time.Time) (out counts) {
	m.Lock()
	defer m.Unlock()
	for _, bucket := range m.buckets {
		if age := now.Unix() - bucket.second; age >= 0 && age < 60 {
			out.merge(bucket.counts)
		}
	}
	return
}

type cooldown struct {
	Host  string `json:"host"`
	Code  int    `json:"code"`
	Until int64  `json:"until"`
}

// Maintain a separate index only on 429/503. Normal requests check one host.
var cooldownIndex = sharedcache.New[[]cooldown]("onebox-active-cooldowns", 1)

func recordCooldown(ctx context.Context, entry cooldown, now time.Time) {
	err := cooldownIndex.Update(ctx, "active", func(old []cooldown, _ bool) (sharedcache.Change[[]cooldown], error) {
		next := make([]cooldown, 0, len(old)+1)
		for _, item := range old {
			if item.Host == entry.Host {
				if item.Until >= entry.Until {
					return sharedcache.Keep[[]cooldown](), nil
				}
			} else if item.Until > now.UnixMilli() {
				next = append(next, item)
			}
		}
		return sharedcache.SetTTL(append(next, entry), time.Hour), nil
	})
	if err != nil {
		slog.Warn("onebox cooldown index unavailable")
	}
}

type Status struct {
	Requests  int        `json:"requests"`
	Limit     int        `json:"limit"`
	Local     counts     `json:"local"`
	Cooldowns []cooldown `json:"cooldowns"`
	Now       int64      `json:"now"`
}

func ReadStatus(ctx context.Context) (Status, error) {
	window, _, err := requestWindow.Get(ctx, "global")
	if err != nil {
		return Status{}, err
	}
	entries, _, err := cooldownIndex.Get(ctx, "active")
	if err != nil {
		return Status{}, err
	}
	now := time.Now()
	out := Status{Now: now.UnixMilli(), Limit: hotdataserve.GetOneboxLimits().GlobalPerMinute, Local: metrics.sum(now), Cooldowns: []cooldown{}}
	for _, item := range window {
		if out.Now-item.At < time.Minute.Milliseconds() {
			out.Requests++
		}
	}
	for _, item := range entries {
		if item.Until > out.Now {
			out.Cooldowns = append(out.Cooldowns, item)
		}
	}
	sort.Slice(out.Cooldowns, func(i, j int) bool { return out.Cooldowns[i].Until < out.Cooldowns[j].Until })
	return out, nil
}
