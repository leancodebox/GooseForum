package authsessionservice

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
)

func TestRedisSessionAuthenticationAfterLogout(t *testing.T) {
	const subprocess = "GOOSEFORUM_AUTH_SESSION_REDIS_TEST"
	url, _ := redistest.Probe(t)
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
	first, second := cachedSessions, sharedcache.NewFenced[authsessions.Token](sessionCacheName, 10000)
	t.Cleanup(func() { _ = first.Clear(context.Background()) })
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}, &users.EntityComplete{}, &authsessions.Token{}, &authsessions.Log{}); err != nil {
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
	if _, err := second.GetOrLoad(t.Context(), key, sessionCacheTTL, func(context.Context) (authsessions.Token, error) {
		return authsessions.Token{}, errors.New("second cache missed the warm session")
	}); err != nil {
		t.Fatal(err)
	}

	cachedSessions = second
	checkRevokeDuringLoad(t, user.Id, auth.Session.Id, first)
	if _, found, err := first.Get(t.Context(), key); err != nil || !found {
		t.Fatalf("current token was evicted: found=%v err=%v", found, err)
	}
	if err := RevokeRaw(c, raw); err != nil {
		t.Fatal(err)
	}
	cachedSessions = first
	if _, err := Authenticate(c, raw, false); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("first cache accepted a logged-out session: %v", err)
	}
}

func checkRevokeDuringLoad(t *testing.T, userID, currentID uint64, reader sharedcache.Cache[authsessions.Token]) {
	t.Helper()
	ctx := t.Context()
	token := authsessions.Token{UserId: userID, TokenHash: hash(uuid.NewString()), TokenVersion: 1, ExpiresAt: time.Now().Add(time.Hour)}
	if err := authsessions.CreateToken(&token); err != nil {
		t.Fatal(err)
	}

	// The reader has a database snapshot, but has not yet returned it for filling.
	c, _ := testContext()
	var calls int
	got, err := reader.GetOrLoad(ctx, token.TokenHash, sessionCacheTTL, func(ctx context.Context) (authsessions.Token, error) {
		calls++
		snapshot, err := authsessions.GetValidToken(ctx, token.TokenHash, time.Now())
		if err != nil {
			t.Fatalf("load live token: %v", err)
		}
		if err := RevokeOthers(c, userID, currentID); err != nil {
			t.Fatalf("revoke others: %v", err)
		}
		return snapshot, nil
	})
	if err == nil || got.Id != 0 || calls != 1 {
		t.Fatalf("revoked snapshot=%d, calls=%d, err=%v", got.Id, calls, err)
	}
	if _, found, err := reader.Get(ctx, token.TokenHash); err != nil || found {
		t.Fatalf("stale cache entry: found=%v, err=%v", found, err)
	}
	if _, err := authsessions.GetValidToken(ctx, token.TokenHash, time.Now()); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("database token after revocation: %v", err)
	}
}
