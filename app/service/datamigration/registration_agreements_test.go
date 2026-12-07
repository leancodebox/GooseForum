package datamigration

import (
	"encoding/json"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"gorm.io/gorm"
)

func TestMoveRegistrationAgreements(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	const raw = `{"zh":{"terms":{"title":"旧条款","body":"正文"}}}`
	site := pageConfig.Entity{PageType: pageConfig.SiteSettings, Config: `{"siteName":"forum","agreements":` + raw + `}`}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := MoveRegistrationAgreements(db); err != nil {
			t.Fatal(err)
		}
	}
	var moved pageConfig.Entity
	if err := db.Where("page_type = ?", pageConfig.RegistrationAgreements).First(&moved).Error; err != nil || moved.Config != raw {
		t.Fatalf("agreement=%+v err=%v", moved, err)
	}
	if err := db.First(&site, site.Id).Error; err != nil || site.Config != `{"siteName":"forum"}` {
		t.Fatalf("site=%+v err=%v", site, err)
	}
}

func TestMoveRegistrationAgreementsPreservesBothSources(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	rows := []pageConfig.Entity{
		{PageType: pageConfig.SiteSettings, Config: `{"agreements":{"en":{"terms":{"body":"old"},"privacy":{"body":"keep"}}}}`},
		{PageType: pageConfig.RegistrationAgreements, Config: `{"en":{"terms":{"body":"new"}}}`},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err := MoveRegistrationAgreements(db); err != nil {
		t.Fatal(err)
	}
	var row pageConfig.Entity
	if err := db.Where("page_type = ?", pageConfig.RegistrationAgreements).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	var config pageConfig.AgreementsConfig
	if err := json.Unmarshal([]byte(row.Config), &config); err != nil {
		t.Fatal(err)
	}
	if config["en"].Terms.Body != "new" || config["en"].Privacy.Body != "keep" {
		t.Fatalf("merged config: %s", row.Config)
	}
}
