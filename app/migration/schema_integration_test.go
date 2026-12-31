package migration

import (
	"os"
	"slices"
	"testing"

	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPostgresSchemaMigration(t *testing.T) {
	testSchemaMigration(t, "GOOSEFORUM_POSTGRES_TEST_DSN", postgres.Open)
}

func TestMySQLSchemaMigration(t *testing.T) {
	testSchemaMigration(t, "GOOSEFORUM_MYSQL_TEST_DSN", mysql.Open)
}

func testSchemaMigration(t *testing.T, dsnEnv string, open func(string) gorm.Dialector) {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skipf("%s is not set", dsnEnv)
	}

	db, err := gorm.Open(open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get database connection: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	hadListIndex := db.Migrator().HasIndex(&topics.Entity{}, "idx_topics_list_default")
	models := append(defaultSchemaModels(), &filedata.Entity{}, &storageprofile.Connection{}, &storageprofile.Settings{})
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("migrate database schema: %v", err)
	}
	// Existing same-named indexes are upgraded by version 37, not AutoMigrate.
	if hadListIndex {
		return
	}
	indexes, err := db.Migrator().GetIndexes(&topics.Entity{})
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range indexes {
		if idx.Name() == "idx_topics_list_default" {
			cols := slices.Clone(idx.Columns())
			slices.Sort(cols) // PostgreSQL metadata may be unordered.
			if !slices.Equal(cols, []string{"deleted_at", "id", "main_category_id", "pin_weight", "process_status", "status", "updated_at"}) {
				t.Fatalf("unexpected list index: %v", cols)
			}
			return
		}
	}
	t.Fatal("missing topic list index")
}
