package moderationservice

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/internal/redistest"
	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
)

func BenchmarkModeratorLookup(b *testing.B) {
	defer Invalidate()
	for _, size := range []int{100, 1000, 10000} {
		grants := make(map[uint64]moderators.Scope)
		for i := range size / 5 {
			grants[uint64(i+1)] = moderators.Scope{CategoryIDs: []uint64{1, 2, 3, 4, 5}}
		}
		if err := localScopes.Set(b.Context(), "enabled", grants, time.Minute); err != nil {
			b.Fatal(err)
		}
		ids := []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 10001, 10002, 10003, 10004, 10005, 10006, 10007, 10008, 10009, 10010}
		b.Run(fmt.Sprintf("%d/single", size), func(b *testing.B) {
			for b.Loop() {
				if IsModerator(10001) {
					b.Fatal("unexpected moderator")
				}
			}
		})
		b.Run(fmt.Sprintf("%d/batch", size), func(b *testing.B) {
			for b.Loop() {
				if len(FilterUserIDsForCategory(ids, 2)) != 10 {
					b.Fatal("wrong batch")
				}
			}
		})
	}
}

func TestModeratorIndex(t *testing.T) {
	defer Invalidate()
	if err := localScopes.Set(t.Context(), "enabled", map[uint64]moderators.Scope{
		1: {Global: true}, 2: {CategoryIDs: []uint64{3, 4}}, 3: {CategoryIDs: []uint64{4}},
	}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if IsModerator(0) || IsModerator(4) || !IsModerator(1) || !IsModerator(2) {
		t.Fatal("incorrect moderator membership")
	}
	ids := []uint64{0, 2, 3, 2, 1, 4, 1}
	if got := FilterUserIDsForCategory(ids, 3); !slices.Equal(got, []uint64{2, 1}) {
		t.Fatal(got)
	}
	if got := FilterUserIDsForCategory(ids, 4); !slices.Equal(got, []uint64{2, 3, 1}) {
		t.Fatal(got)
	}
	if FilterUserIDsForCategory(ids, 0) != nil {
		t.Fatal("zero category")
	}
}

// Use a fresh process because the backend is frozen at first use.
func TestClusterModeratorRevocation(t *testing.T) {
	url, _ := redistest.Probe(t)
	if os.Getenv("GF_MODERATOR_CHILD") == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestClusterModeratorRevocation$")
		cmd.Env = append(os.Environ(), "GF_MODERATOR_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	preferences.Set("cache.driver", "redis")
	preferences.Set("cache.redis.url", url)
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&moderators.Entity{}); err != nil {
		t.Fatal(err)
	}
	row := moderators.Entity{UserId: 987654, ScopeType: moderators.ScopeCategory, ScopeId: 47, Status: moderators.StatusEnabled}
	if err := moderators.Save(&row); err != nil {
		t.Fatal(err)
	}
	defer moderators.Delete(&row)
	ids := []uint64{row.UserId}
	if !IsModerator(row.UserId) || len(FilterUserIDsForCategory(ids, 47)) != 1 {
		t.Fatal("grant not visible")
	}
	if _, ids := PageScope(row.UserId); !slices.Equal(ids, []uint64{47}) {
		t.Fatal("page scope missing")
	}
	if err := moderators.Delete(&row); err != nil {
		t.Fatal(err)
	}
	// No local invalidation: another instance removed the grant.
	if global, ids := PageScope(row.UserId); global || len(ids) != 0 {
		t.Fatal("revoked page scope retained")
	}
	if IsModerator(row.UserId) || len(FilterUserIDsForCategory(ids, 47)) != 0 {
		t.Fatal("revoked grant retained")
	}
}
