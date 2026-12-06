package sharedcache

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/localcache"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func TestConfigurationIsFrozenBeforeLazyCacheInitialization(t *testing.T) {
	if runInFreshProcess(t) {
		return
	}
	original := preferences.GetString("cache.driver", "memory")
	defer preferences.Set("cache.driver", original)
	originalSelection := selection
	selection = &backendSelection{}
	defer func() { selection = originalSelection }()
	preferences.Set("cache.driver", "unsupported")
	c := New[int]("lazy-after-config-change", 0)
	if _, _, err := c.Get(t.Context(), "key"); err == nil {
		t.Fatal("unconfigured cache ignored invalid driver")
	}
	if _, err := NewState().ReadMany(t.Context(), []string{"key"}); err == nil {
		t.Fatal("unconfigured state ignored invalid driver")
	}
	if err := localcache.New[int]("local", 1).Set(t.Context(), "key", 1, time.Minute); err != nil {
		t.Fatalf("local cache consulted deployment config: %v", err)
	}
	if err := ConfigureFromPreferences(); err == nil {
		t.Fatal("unknown driver was accepted")
	}
	preferences.Set("cache.driver", "memory")
	if err := ConfigureFromPreferences(); err != nil {
		t.Fatal(err)
	}
	preferences.Set("cache.driver", "unsupported")
	if err := ConfigureFromPreferences(); err != nil {
		t.Fatalf("running process reread backend configuration: %v", err)
	}
	for range 2 {
		if value, err := c.GetOrLoad(t.Context(), "key", time.Minute, func(context.Context) (int, error) { return 7, nil }); err != nil || value != 7 {
			t.Fatalf("lazy cache initialization after config change = %d, %v", value, err)
		}
	}
}

// Configuration is process-wide and freezes after the first successful startup.
func runInFreshProcess(t *testing.T) bool {
	t.Helper()
	const marker = "GOOSEFORUM_CACHE_TEST_PROCESS"
	if os.Getenv(marker) == t.Name() {
		return false
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), marker+"="+t.Name())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child process: %v\n%s", err, output)
	}
	return true
}

func updateExisting[V any](ctx context.Context, c Cache[V], key string, fn func(V) V, ttl time.Duration) bool {
	var found bool
	err := c.Update(ctx, key, func(v V, exists bool) (Change[V], error) {
		found = exists
		if !exists {
			return Keep[V](), nil
		}
		return SetTTL(fn(v), ttl), nil
	})
	return found && err == nil
}
