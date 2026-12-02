package authsessionservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/redis/go-redis/v9"
)

func TestRedisSessionAuthenticationAfterLogout(t *testing.T) {
	const subprocess = "GOOSEFORUM_AUTH_SESSION_REDIS_TEST"
	url, options := redistest.Probe(t)
	if os.Getenv(subprocess) != "1" {
		// Startup freezes the driver, so this test needs isolated preferences.
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run", "^TestRedisSessionAuthenticationAfterLogout$")
		cmd.Env = append(os.Environ(), subprocess+"=1", "GOOSEFORUM_TEST_REDIS_URL="+url)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("Redis session test: %v\n%s", err, output)
		}
		return
	}

	prefix := "test-auth-session-" + uuid.NewString()
	preferences.Set("cache.driver", "redis")
	preferences.Set("cache.redis.url", url)
	preferences.Set("cache.redis.prefix", prefix)
	if err := sharedcache.ConfigureFromPreferences(); err != nil {
		t.Fatal(err)
	}
	ConfigureCache()
	first, second := cachedSessions, newSessionCache()

	// Inspect the pre-refactor key and payload for rolling-upgrade compatibility.
	client := redis.NewClient(options)
	namespace := fmt.Sprintf("gooseforum:cache:v1:%d:%s:auth-sessions", len(prefix), prefix)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := client.Del(ctx, namespace).Err(); err != nil {
			t.Error(err)
		}
		_ = client.Close()
	})

	db := dbconnect.Connect()
	if err := db.AutoMigrate(&users.EntityComplete{}, &authsessions.Token{}, &authsessions.Log{}); err != nil {
		t.Fatal(err)
	}
	user := users.EntityComplete{Username: "redis-session-" + uuid.NewString(), TokenVersion: 1}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("user_id = ?", user.Id).Delete(&authsessions.Log{})
		db.Where("user_id = ?", user.Id).Delete(&authsessions.Token{})
		db.Unscoped().Delete(&user)
	})
	c, recorder := testContext()
	if err := Issue(c, user.Id, user.TokenVersion, LoginDetails{Method: "password"}); err != nil {
		t.Fatal(err)
	}
	raw := recorder.Header().Get("New-Token")
	auth, err := Authenticate(c, raw, false)
	if err != nil {
		t.Fatal(err)
	}
	key := hash(raw)
	wire, err := client.HGet(t.Context(), namespace, "token:"+key).Result()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(wire, "\n", 3)
	var token authsessions.Token
	if len(parts) != 3 || parts[0] != fmt.Sprintf("user:%d", user.Id) ||
		json.Unmarshal([]byte(parts[2]), &token) != nil || token.Id != auth.Session.Id || token.TokenHash != key {
		t.Fatal("session no longer uses the existing Redis format")
	}
	if _, err := second.GetOrLoad(key, time.Now(), func() (authsessions.Token, error) {
		return authsessions.Token{}, errors.New("second cache missed the warm session")
	}); err != nil {
		t.Fatal(err)
	}

	cachedSessions = second
	if err := RevokeRaw(c, raw); err != nil {
		t.Fatal(err)
	}
	cachedSessions = first
	if _, err := Authenticate(c, raw, false); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("first cache accepted a logged-out session: %v", err)
	}
}
