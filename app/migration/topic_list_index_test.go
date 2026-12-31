package migration

import (
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
)

func TestSQLiteTopicListIndex(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&pageConfig.Entity{}))
	must(db.Create(&pageConfig.Entity{PageType: pageConfig.Migration, Config: "35"}).Error)
	checkVersion := func(want uint32) {
		t.Helper()
		got, err := pageConfig.GetMigrationVersionWithDB(db)
		if err != nil || got != want {
			t.Fatalf("migration version %d, want %d: %v", got, want, err)
		}
	}
	// A failed rebuild preserves the original index.
	must(db.Exec("CREATE TABLE topics(id INTEGER PRIMARY KEY)").Error)
	must(db.Exec("CREATE INDEX idx_topics_list_default ON topics(id)").Error)
	if migrateTopicListIndex(db) == nil || !db.Migrator().HasIndex(&topics.Entity{}, "idx_topics_list_default") {
		t.Fatal("expected rollback with original index")
	}
	checkVersion(35)
	must(db.Migrator().DropTable(&topics.Entity{}))
	must(db.AutoMigrate(&topics.Entity{}))
	must(db.Create(&topics.Entity{Id: 1, MainCategoryId: 1, Status: 1}).Error)
	must(migrateTopicListIndex(db))
	checkVersion(36)
	if migrateTopicListIndex(db) == nil {
		t.Fatal("duplicate upgrade should fail the version check")
	}
	checkVersion(36)
	must(migrateServerTopicListIndex(db))
	checkVersion(37)
	if migrateServerTopicListIndex(db) == nil {
		t.Fatal("duplicate server upgrade should fail the version check")
	}
	checkVersion(37)
	must(db.AutoMigrate(&topics.Entity{}))
	var columns []string
	must(db.Raw("SELECT name FROM pragma_index_info('idx_topics_list_default') ORDER BY seqno").Scan(&columns).Error)
	if !slices.Equal(columns, []string{"status", "process_status", "pin_weight", "updated_at", "id", "main_category_id", "deleted_at"}) {
		t.Fatalf("unexpected list index: %v", columns)
	}
	var row topics.Entity
	must(db.First(&row, 1).Error)
}
