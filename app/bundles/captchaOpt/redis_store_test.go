package captchaOpt

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/redis/go-redis/v9"
)

func TestRedisImageCaptchaAcrossCaches(t *testing.T) {
	const subprocess = "GOOSEFORUM_IMAGE_CAPTCHA_REDIS_TEST"
	if os.Getenv(subprocess) != "1" {
		url, _ := redistest.Probe(t)
		// Startup freezes the backend. Run with isolated preferences and cache state.
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run", "^TestRedisImageCaptchaAcrossCaches$")
		cmd.Env = append(os.Environ(), subprocess+"=1", "GOOSEFORUM_TEST_REDIS_URL="+url)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Redis captcha test: %v\n%s", err, output)
		}
		return
	}

	preferences.Set("cache.driver", "redis")
	preferences.Set("cache.redis.url", os.Getenv("GOOSEFORUM_TEST_REDIS_URL"))
	prefix := "test-image-captcha-" + uuid.NewString()
	preferences.Set("cache.redis.prefix", prefix)
	if err := sharedcache.ConfigureFromPreferences(); err != nil {
		t.Fatal(err)
	}
	answers := sharedcache.New[string](captchaNamespace, 0)
	t.Cleanup(func() {
		if err := answers.Clear(context.Background()); err != nil {
			t.Error(err)
		}
	})
	other := &captchaStore{answers: answers}
	id, image := GenerateCaptcha()
	if id == "" || image == "" {
		t.Fatal("captcha generation failed")
	}
	_, options := redistest.Probe(t)
	client := redis.NewClient(options)
	t.Cleanup(func() { _ = client.Close() })
	namespace := fmt.Sprintf("gooseforum:cache:v1:%d:%s:%s", len(prefix), prefix, captchaNamespace)
	ttl, err := client.HPTTL(t.Context(), namespace, "entry:"+id).Result()
	if err != nil || len(ttl) != 1 || ttl[0] <= 0 || ttl[0] > captchaExpiration.Milliseconds() {
		t.Fatalf("captcha TTL = %v, %v", ttl, err)
	}
	answer := other.Get(id, false)
	if answer == "" {
		t.Fatal("second cache could not read the challenge")
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for _, store := range []*captchaStore{imageCaptcha, other} {
		for range 8 {
			wg.Go(func() {
				if store.Verify(id, answer, true) {
					successes.Add(1)
				}
			})
		}
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("challenge accepted %d times", successes.Load())
	}
	if err := other.Set("wrong", answer); err != nil {
		t.Fatal(err)
	}
	if VerifyCaptcha("wrong", "incorrect") || other.Verify("wrong", answer, true) {
		t.Fatal("an incorrect answer did not consume the challenge")
	}
	if err := other.Set("expired", answer); err != nil {
		t.Fatal(err)
	}
	if err := client.HPExpireAt(t.Context(), namespace, time.Now().Add(-time.Minute), "entry:expired").Err(); err != nil {
		t.Fatal(err)
	}
	if VerifyCaptcha("expired", answer) {
		t.Fatal("expired challenge was accepted")
	}
}
