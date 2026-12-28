package storageprofile

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestUpgradePreservesExistingUploadModes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Exec(`CREATE TABLE storage_connections (id text PRIMARY KEY, name text NOT NULL, driver text NOT NULL, purpose text NOT NULL, settings_json text)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO storage_connections VALUES
 ('a','old','s3','image','{}'),
 ('b','server','s3','image','{"proxyUpload":true}'),
 ('c','direct','s3','image','{"proxyUpload":false}'),
 ('d','private','s3','attachment','{}')`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Connection{}); err != nil {
		t.Fatal(err)
	}
	var rows []Connection
	if err := db.Order("id").Find(&rows).Error; err != nil || len(rows) != 4 {
		t.Fatalf("rows=%d: %v", len(rows), err)
	}
	for i, mode := range []UploadMode{UploadDirect, UploadProxy, UploadDirect, UploadProxy} {
		if got := rows[i].EffectiveUploadMode(); got != mode {
			t.Errorf("%s: got %s, want %s", rows[i].Name, got, mode)
		}
	}
}
