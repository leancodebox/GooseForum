package users

import (
	"strings"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestIdentityInfersSelectedColumnsFromReadModel(t *testing.T) {
	conn, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	query := conn.ToSQL(func(tx *gorm.DB) *gorm.DB {
		var identity Identity
		return tx.Table(tableName).Model(&EntityComplete{}).Where("id = ?", 1).First(&identity)
	})
	if strings.Contains(query, "SELECT *") {
		t.Fatalf("identity query did not infer columns from read model: %s", query)
	}
	for _, column := range []string{"id", "username"} {
		if !strings.Contains(query, column) {
			t.Fatalf("identity query missing %s: %s", column, query)
		}
	}
}

func TestTopicAuthorsPreserveAvatarRestrictionsAndSoftDelete(t *testing.T) {
	db := dbconnect.Connect()
	active, deleted := identityTestUser(t), identityTestUser(t)
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	active.AvatarUrl = "/static/pic/7.webp"
	active.RestrictionStatus = RestrictionSuspended
	active.WornBadgeCode = "example"
	expired := time.Now().Add(-time.Hour)
	for _, until := range []*time.Time{nil, &expired} {
		active.RestrictionUntil = until
		if err := db.Model(&active).Select("avatar_url", "restriction_status", "restriction_until", "worn_badge_code").Updates(&active).Error; err != nil {
			t.Fatal(err)
		}
		rows, err := TopicAuthors(t.Context(), []uint64{active.Id, deleted.Id})
		if err != nil || len(rows) != 1 || rows[0].Id != active.Id || rows[0].Username != active.Username || rows[0].WornBadgeCode != active.WornBadgeCode || rows[0].GetWebAvatarUrl() != active.GetWebAvatarUrl() {
			t.Fatalf("topic authors: %+v, error %v", rows, err)
		}
	}
	sql := db.ToSQL(func(tx *gorm.DB) *gorm.DB {
		var rows []*TopicAuthor
		return tx.Table(tableName).Model(&EntityComplete{}).Where("id IN ?", []uint64{active.Id, deleted.Id}).Find(&rows)
	})
	if strings.Contains(sql, "SELECT *") || strings.Contains(sql, "email") || strings.Contains(sql, "password") || !strings.Contains(sql, "deleted_at") {
		t.Fatal(sql)
	}
	if db.Dialector.Name() == "sqlite" {
		var plan []struct{ Detail string }
		if err := db.Raw("EXPLAIN QUERY PLAN " + sql).Scan(&plan).Error; err != nil {
			t.Fatal(err)
		}
		t.Log(plan)
	}
}
