package oneboxservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRequestBudget(t *testing.T) {
	resetBudget(t)
	now := time.Now()
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if take(t.Context(), "example.org", now) {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != 4 {
		t.Fatalf("allowed %d in burst", allowed.Load())
	}
	for i := 1; i <= 8; i++ {
		if !take(t.Context(), "example.org", now.Add(time.Duration(i)*time.Second)) {
			t.Fatal("budget exhausted too early")
		}
	}
	if take(t.Context(), "example.org", now.Add(10*time.Second)) {
		t.Fatal("host minute limit ignored")
	}
	for i := range 48 {
		if !take(t.Context(), fmt.Sprintf("host%d.test", i), now.Add(10*time.Second)) {
			t.Fatal("unrelated host blocked")
		}
	}
	if take(t.Context(), "other.test", now.Add(59*time.Second)) || !take(t.Context(), "example.org", now.Add(time.Minute)) {
		t.Fatal("global rolling budget or expiry incorrect")
	}
}

func TestPreviewHostBackoff(t *testing.T) {
	for _, status := range []int{429, 503} {
		resetBudget(t)
		hits := 0
		b := budgetTransport{base: previewTransport(func(r *http.Request) (*http.Response, error) {
			hits++
			return &http.Response{StatusCode: status, Header: http.Header{"Retry-After": {"300"}}}, nil
		})}
		req, _ := http.NewRequest("GET", "https://example.org/page", nil)
		if _, err := b.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
		req.URL.Path = "/cover"
		if _, err := b.RoundTrip(req); !errors.Is(err, errBusy) || hits != 1 {
			t.Fatal("cooldown did not stop second request")
		}
		s, err := ReadStatus(t.Context())
		if err != nil || s.Requests != 1 || s.Local.Limited == 0 || len(s.Cooldowns) != 1 {
			t.Fatalf("incorrect status: %+v, err=%v", s, err)
		}
		entry := s.Cooldowns[0]
		if entry.Host != "example.org" || entry.Code != status || entry.Until-s.Now < 290000 {
			t.Fatalf("incorrect cooldown: %+v", entry)
		}
		if take(t.Context(), "example.org", time.Now().Add(4*time.Minute)) || !take(t.Context(), "example.org", time.Now().Add(6*time.Minute)) {
			t.Fatal("Retry-After was not respected")
		}
	}
}

func resetBudget(t *testing.T) {
	t.Helper()
	for _, clear := range []func(context.Context) error{requestWindow.Clear, hostCooldowns.Clear, authorQuotas.Clear, cooldownIndex.Clear} {
		if err := clear(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecentMetrics(t *testing.T) {
	var m counters
	m.add(counts{Lookups: 1, Hits: 1})
	m.add(counts{Lookups: 1, Fetches: 1})
	now := time.Now()
	if m.sum(now) != (counts{Lookups: 2, Hits: 1, Fetches: 1}) || m.sum(now.Add(time.Minute)) != (counts{}) {
		t.Fatal("incorrect 60-second window")
	}
}

func TestAuthorQuota(t *testing.T) {
	resetBudget(t)
	now := time.Now()
	for range 6 {
		if !allow(t.Context(), 42, now) {
			t.Fatal("quota exhausted early")
		}
	}
	if allow(t.Context(), 42, now) || !allow(t.Context(), 43, now) || !allow(t.Context(), 42, now.Add(time.Minute)) {
		t.Fatal("incorrect author isolation or expiry")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if take(ctx, "example.org", now) || allow(ctx, 44, now) {
		t.Fatal("budget errors should fail closed")
	}
}
