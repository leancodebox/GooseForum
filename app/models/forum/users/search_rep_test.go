package users

import (
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
)

func TestUserSearchFallbackVisibility(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&EntityComplete{}); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	rows := []EntityComplete{
		{Username: "idxq_normal", Nickname: "索引用例甲", RestrictionStatus: RestrictionNormal},
		{Username: "idxq_suspended", Nickname: "索引用例乙", RestrictionStatus: RestrictionSuspended},
		{Username: "idxq_banned", Nickname: "索引用例丙", RestrictionStatus: RestrictionBanned},
		{Username: "idxq_expired", Nickname: "索引用例丁", RestrictionStatus: RestrictionBanned, RestrictionUntil: &past},
		{Username: "idxq_deleted", Nickname: "索引用例戊", RestrictionStatus: RestrictionNormal},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Unscoped().Where("username_lower >= ? AND username_lower < ?", "idxq_", "idxq_~").Delete(&EntityComplete{})
	})
	if err := db.Delete(&rows[4]).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		q             string
		scope         SearchScope
		offset, limit int
		want          []string
	}{
		{"索引用例", DirectorySearch, 0, 10, []string{"idxq_expired", "idxq_normal"}},
		{"索引用例", AdminNameSearch, 0, 10, []string{"idxq_banned", "idxq_expired", "idxq_normal", "idxq_suspended"}},
		{"idxq_", DirectorySearch, 1, 1, []string{"idxq_normal"}},
		{"idxq_", MentionSearch, 0, 8, []string{"idxq_expired", "idxq_normal", "idxq_suspended"}},
		{"索引用例", MentionSearch, 0, 8, []string{"idxq_expired", "idxq_normal", "idxq_suspended"}},
	} {
		got, err := SearchNames(t.Context(), tc.q, tc.scope, tc.offset, tc.limit)
		if err != nil || len(got) != len(tc.want) {
			t.Fatalf("%+v: %+v %v", tc, got, err)
		}
		for i, row := range got {
			if row.Username != tc.want[i] {
				t.Fatal(tc, got)
			}
		}
	}
}
