package moderationservice

import (
	"fmt"
	"slices"
	"testing"

	"github.com/leancodebox/GooseForum/app/models/forum/moderators"
)

func BenchmarkModeratorLookup(b *testing.B) {
	defer Invalidate()
	for _, size := range []int{100, 1000, 10000} {
		grants := make([]Grant, size)
		for i := range grants {
			grants[i] = Grant{UserID: uint64(i/5 + 1), ScopeType: moderators.ScopeCategory, ScopeID: uint64(i%5 + 1)}
		}
		snapshotValue.Store(newSnapshot(grants))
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
	snapshotValue.Store(newSnapshot([]Grant{
		{UserID: 1, ScopeType: moderators.ScopeGlobal},
		{UserID: 2, ScopeType: moderators.ScopeCategory, ScopeID: 3},
		{UserID: 2, ScopeType: moderators.ScopeCategory, ScopeID: 4},
		{UserID: 3, ScopeType: moderators.ScopeCategory, ScopeID: 4},
	}))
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
