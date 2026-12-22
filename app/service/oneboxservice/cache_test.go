package oneboxservice

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
)

func TestMain(m *testing.M) {
	// Tests clear entire namespaces. Never reuse a configured deployment prefix.
	preferences.Set("cache.driver", "memory")
	if addr := os.Getenv("GOOSEFORUM_TEST_REDIS_URL"); addr != "" {
		preferences.Set("cache.driver", "redis")
		preferences.Set("cache.redis.url", addr)
		preferences.Set("cache.redis.prefix", "onebox-test-"+uuid.NewString())
	}
	os.Exit(m.Run())
}

func TestRedisPreviewSharing(t *testing.T) {
	if os.Getenv("GOOSEFORUM_TEST_REDIS_URL") == "" {
		t.Skip("set GOOSEFORUM_TEST_REDIS_URL for Redis integration")
	}
	ctx := t.Context()
	resetBudget(t)
	page := cachedPage{Title: "Title", Description: "Description", CoverURL: "https://example.org/cover"}
	if err := drafts.Set(ctx, "example", page, time.Minute); err != nil {
		t.Fatal(err)
	}
	peer := sharedcache.New[cachedPage]("onebox-metadata", 256)
	if got, found, err := peer.Get(ctx, "example"); err != nil || !found || got != page {
		t.Fatalf("metadata not shared: %+v, %v", got, err)
	}
	if !take(ctx, "example.org", time.Now()) {
		t.Fatal("first attempt rejected")
	}
	window := sharedcache.New[[]attempt]("onebox-requests", 1)
	if got, _, err := window.Get(ctx, "global"); err != nil || len(got) != 1 || got[0].Host != "example.org" {
		t.Fatalf("budget not shared: %+v, %v", got, err)
	}
}
