package migration

import (
	"os"
	"testing"

	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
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

	models := append(defaultSchemaModels(), &filedata.Entity{}, &storageprofile.Connection{}, &storageprofile.Settings{})
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("migrate database schema: %v", err)
	}
}
