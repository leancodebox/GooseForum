package oneboxservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

var errBusy = errors.New("onebox request budget exhausted")

var authorQuotas = sharedcache.New[int]("onebox-authors", 4096)

// At most 300 new hosts per minute can enter cooldown for up to an hour.
var hostCooldowns = sharedcache.New[int64]("onebox-cooldowns", 300*60)
var requestWindow = sharedcache.New[[]attempt]("onebox-requests", 1)

func allow(ctx context.Context, author uint64, now time.Time) bool {
	limit := hotdataserve.GetOneboxLimits().AuthorPerMinute
	key := fmt.Sprintf("%d:%d", author, now.Unix()/60)
	return authorQuotas.Update(ctx, key, func(count int, _ bool) (sharedcache.Change[int], error) {
		if count >= limit {
			return sharedcache.Keep[int](), errBusy
		}
		return sharedcache.SetTTL(count+1, time.Minute), nil
	}) == nil
}

// Charge each HTTP hop, including redirects, oEmbed and thumbnails. A busy
// destination is skipped, not queued for a later burst.
type budgetTransport struct {
	base http.RoundTripper
}

type attempt struct {
	Host string
	At   int64
}

func take(ctx context.Context, host string, now time.Time) bool {
	limits := hotdataserve.GetOneboxLimits()
	ms := now.UnixMilli()
	until, _, err := hostCooldowns.Get(ctx, host)
	if err != nil || ms < until {
		return false
	}
	// Reserve both limits atomically. Update may retry; don't mutate old.
	return requestWindow.Update(ctx, "global", func(old []attempt, _ bool) (sharedcache.Change[[]attempt], error) {
		recent := make([]attempt, 0, len(old)+1)
		perHost, burst := 0, 0
		for _, a := range old {
			if ms-a.At >= time.Minute.Milliseconds() {
				continue
			}
			recent = append(recent, a)
			if a.Host == host {
				perHost++
				if ms-a.At < time.Second.Milliseconds() {
					burst++
				}
			}
		}

		if len(recent) >= limits.GlobalPerMinute || perHost >= limits.HostPerMinute || burst >= limits.HostPerSecond {
			return sharedcache.Keep[[]attempt](), errBusy
		}
		return sharedcache.SetTTL(append(recent, attempt{host, ms}), time.Minute), nil
	}) == nil
}

func (b *budgetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := strings.ToLower(strings.TrimSuffix(req.URL.Hostname(), "."))
	if !take(req.Context(), host, time.Now()) {
		metrics.add(counts{Limited: 1})
		return nil, errBusy
	}
	res, err := b.base.RoundTrip(req)
	if err != nil || (res.StatusCode != http.StatusTooManyRequests && res.StatusCode != http.StatusServiceUnavailable) {
		return res, err
	}
	now := time.Now()
	until := now.Add(time.Duration(hotdataserve.GetOneboxLimits().CooldownSeconds) * time.Second)
	value := res.Header.Get("Retry-After")
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		if requested := now.Add(time.Duration(seconds) * time.Second); requested.After(until) {
			until = requested
		}
	} else if date, err := http.ParseTime(value); err == nil && date.After(until) {
		until = date
	}
	if until.After(now.Add(time.Hour)) {
		until = now.Add(time.Hour)
	}
	if err := hostCooldowns.Update(context.WithoutCancel(req.Context()), host, func(old int64, _ bool) (sharedcache.Change[int64], error) {
		if old >= until.UnixMilli() {
			return sharedcache.Keep[int64](), nil
		}
		return sharedcache.SetTTL(until.UnixMilli(), until.Sub(now)), nil
	}); err != nil {
		slog.Warn("onebox cooldown write failed", "host", host)
	} else {
		recordCooldown(context.WithoutCancel(req.Context()), cooldown{Host: host, Code: res.StatusCode, Until: until.UnixMilli()}, now)
	}
	return res, nil
}
