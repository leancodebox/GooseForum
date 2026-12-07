package usersearchservice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/meilisearch/meilisearch-go"
)

func TestHealthySearchNeverReadsDatabase(t *testing.T) {
	for expectedCount, body := range []string{`{"hits":[]}`, `{"hits":[{"id":"9007199254740993","username":"user","nickname":"小王"}]}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/indexes/users/search" {
				t.Errorf("unexpected request %s", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		client := meilisearch.New(srv.URL)
		hits, err := search(context.Background(), client, &cooldown{}, "小王", users.DirectorySearch, 0, 25, func(context.Context, string, users.SearchScope, int, int) ([]users.SearchRow, error) {
			t.Fatal("healthy search read database")
			return nil, nil
		})
		srv.Close()
		if err != nil || len(hits) != expectedCount || (len(hits) > 0 && hits[0].ID != "9007199254740993") {
			t.Fatal(hits, err)
		}
	}
}

func TestDisabledAndFailingSearchFallBack(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	gate := &cooldown{}
	fallback := func(context.Context, string, users.SearchScope, int, int) ([]users.SearchRow, error) {
		return []users.SearchRow{{Id: 7, Username: "alice"}}, nil
	}
	client := meilisearch.New(srv.URL)
	for _, c := range []meilisearch.ServiceManager{nil, client, client} {
		hits, err := search(context.Background(), c, gate, "al", users.MentionSearch, 0, 8, fallback)
		if err != nil || len(hits) != 1 || hits[0].ID != "7" {
			t.Fatal(hits, err)
		}
	}
	if attempts != 1 {
		t.Fatalf("expected one remote request, got %d", attempts)
	}
}

func TestCooldownSingleProbeAndRecovery(t *testing.T) {
	var g cooldown
	now := time.Now()
	for _, delay := range append(delays[:], delays[len(delays)-1]) {
		generation, ok := g.begin(now)
		if !ok {
			t.Fatal("missing probe")
		}
		if g.failures > 0 {
			if _, ok := g.begin(now); ok {
				t.Fatal("duplicate probe")
			}
		}
		g.finish(generation, errors.New("unavailable"), false, now)
		now = now.Add(delay)
		if _, ok := g.begin(now.Add(-time.Millisecond)); ok {
			t.Fatal("early probe")
		}
	}
	gen, _ := g.begin(now)
	g.finish(gen, context.Canceled, true, now)
	gen, ok := g.begin(now)
	if !ok {
		t.Fatal("cancelled probe blocked recovery")
	}
	g.finish(gen, nil, false, now)
	if g.failures != 0 {
		t.Fatal(g.failures)
	}
	for range 2 {
		if _, ok := g.begin(now); !ok {
			t.Fatal("healthy searches should be concurrent")
		}
	}
}

func TestAdminIDMissDoesNotFallBack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/indexes/users/documents/9007199254740993" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"missing document","code":"document_not_found","type":"invalid_request","link":""}`))
	}))
	defer srv.Close()
	hits, err := search(t.Context(), meilisearch.New(srv.URL), &cooldown{}, "9007199254740993", users.AdminIDSearch, 0, 1, func(context.Context, string, users.SearchScope, int, int) ([]users.SearchRow, error) {
		t.Fatal("healthy miss queried SQL")
		return nil, nil
	})
	if err != nil || len(hits) != 0 {
		t.Fatal(hits, err)
	}
}
