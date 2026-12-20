package dailyStats

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestIncrementAcrossDialects(t *testing.T) {
	for _, tt := range []struct {
		name, dsnEnv string
		open         func(string) gorm.Dialector
	}{
		{"sqlite", "", sqlite.Open},
		{"postgres", "GOOSEFORUM_POSTGRES_TEST_DSN", postgres.Open},
		{"mysql", "GOOSEFORUM_MYSQL_TEST_DSN", mysql.Open},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dsn := ":memory:"
			if tt.dsnEnv != "" {
				dsn = os.Getenv(tt.dsnEnv)
				if dsn == "" {
					t.Skipf("%s is not set", tt.dsnEnv)
				}
			}
			db, err := gorm.Open(tt.open(dsn), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			if tt.name == "sqlite" {
				pool.SetMaxOpenConns(1)
			}
			if err := db.AutoMigrate(&Entity{}); err != nil {
				t.Fatal(err)
			}
			key := StatType(fmt.Sprintf("test-increment-%d", time.Now().UnixNano()))
			defer db.Where("stat_key = ?", key).Delete(&Entity{})
			day := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
			add := func(date time.Time, delta int64) error {
				return incrementWithDB(db.Table(tableName), date, key, delta)
			}
			if err := add(day, 2); err != nil {
				t.Fatal(err)
			}
			if err := add(day.AddDate(0, 0, 1), 7); err != nil {
				t.Fatal(err)
			}
			const workers = 8
			errs := make(chan error, workers)
			for range workers {
				go func() { errs <- add(day, 3) }()
			}
			for range workers {
				if err := <-errs; err != nil {
					t.Error(err)
				}
			}
			var totals []int64
			if err := db.Table(tableName).Where("stat_key = ?", key).Order("stat_date").Pluck(fieldStatValue, &totals).Error; err != nil {
				t.Fatal(err)
			}
			if len(totals) != 2 || totals[0] != 2+workers*3 || totals[1] != 7 {
				t.Fatalf("daily totals = %v, want [26 7]", totals)
			}
		})
	}
}
