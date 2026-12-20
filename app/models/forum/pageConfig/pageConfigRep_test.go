package pageConfig

import (
	"fmt"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
)

func TestCompareAndSwapLegacySQLiteTimestamp(t *testing.T) {
	db := dbconnect.Connect()
	if db.Dialector.Name() != "sqlite" {
		t.Skip("SQLite datetime storage")
	}
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("legacy-cas-%d", time.Now().UnixNano())
	if err := SaveConfig(key, "{}"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { builder().Where("page_type = ?", key).Delete(&Entity{}) })
	if err := builder().Where("page_type = ?", key).UpdateColumn("updated_at", "2026-11-27 07:21:41").Error; err != nil {
		t.Fatal(err)
	}
	old := GetByPageType(key)
	if saved, err := CompareAndSwapConfig(old, old.Config); err != nil || !saved {
		t.Fatalf("legacy datetime: saved=%v err=%v", saved, err)
	}
	if saved, err := CompareAndSwapConfig(old, "stale"); err != nil || saved {
		t.Fatalf("stale timestamp with identical content: saved=%v err=%v", saved, err)
	}
}

func TestCompareAndSwapConfigRejectsStaleValue(t *testing.T) {
	if err := dbconnect.Connect().AutoMigrate(&Entity{}); err != nil {
		t.Fatalf("migrate page config: %v", err)
	}
	pageType := fmt.Sprintf("test-cas-%d", time.Now().UnixNano())
	if err := SaveConfig(pageType, `{"version":1}`); err != nil {
		t.Fatalf("save initial config: %v", err)
	}
	t.Cleanup(func() { builder().Where("page_type = ?", pageType).Delete(&Entity{}) })

	initial := GetByPageType(pageType)
	saved, err := CompareAndSwapConfig(initial, `{"version":2}`)
	if err != nil || !saved {
		t.Fatalf("first compare-and-swap = %v, %v", saved, err)
	}
	saved, err = CompareAndSwapConfig(initial, `{"version":3}`)
	if err != nil {
		t.Fatalf("stale compare-and-swap: %v", err)
	}
	if saved {
		t.Fatal("stale compare-and-swap overwrote current config")
	}
	if got := GetByPageType(pageType).Config; got != `{"version":2}` {
		t.Fatalf("config = %s", got)
	}
}

func TestLegacySiteSavePreservesPoolAndExplicitEmptyClearsIt(t *testing.T) {
	if err := dbconnect.Connect().AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	old := GetByPageType(SiteSettings)
	t.Cleanup(func() {
		if old.Id == 0 {
			builder().Where("page_type = ?", SiteSettings).Delete(&Entity{})
		} else if err := SaveConfig(SiteSettings, old.Config); err != nil {
			t.Error(err)
		}
	})
	icons := SiteIconImages{Favicon: "/32.png", Touch: "/180.png", Small: "/192.png", Large: "/512.png"}
	initial := SiteSettingsConfig{SiteLogo: icons.Large, SiteIcon: &icons, MaxConcurrentEventPolls: 2048, DefaultLocale: "it", DisableDefaultAvatar: true, AvatarPool: []AvatarOption{{File: "example.png", Enabled: true}}}
	if err := SaveSiteConfig(initial); err != nil {
		t.Fatal(err)
	}
	if err := SaveSiteConfig(SiteSettingsConfig{SiteName: "updated", SiteLogo: icons.Large}); err != nil {
		t.Fatal(err)
	}
	got := GetConfigByPageType(SiteSettings, SiteSettingsConfig{})
	if got.MaxConcurrentEventPolls != 2048 || got.DefaultLocale != "it" || !got.DisableDefaultAvatar || len(got.AvatarPool) != 1 || got.AvatarPool[0] != initial.AvatarPool[0] || got.SiteName != "updated" {
		t.Fatalf("legacy save: %+v", got)
	}
	if got.SiteIcon == nil || *got.SiteIcon != icons {
		t.Fatalf("legacy save lost site icons: %+v", got.SiteIcon)
	}
	got.SiteLogo = "/static/pic/icon.webp"
	got.SiteIcon = nil
	got.AvatarPool = []AvatarOption{}
	if err := SaveSiteConfig(got); err != nil {
		t.Fatal(err)
	}
	reset := GetConfigByPageType(SiteSettings, SiteSettingsConfig{})
	if reset.SiteIcon != nil || reset.SiteLogo != got.SiteLogo {
		t.Fatalf("icon reset failed: %+v", reset)
	}
	if pool := reset.AvatarPool; pool == nil || len(pool) != 0 {
		t.Fatalf("explicit empty pool = %#v", pool)
	}
}

func TestOAuthUpdatePreservesConcurrentSecretRotation(t *testing.T) {
	if err := dbconnect.Connect().AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	old := GetByPageType(OAuthSettings)
	t.Cleanup(func() {
		if old.Id == 0 {
			builder().Where("page_type = ?", OAuthSettings).Delete(&Entity{})
			return
		}
		if err := SaveConfig(OAuthSettings, old.Config); err != nil {
			t.Error(err)
		}
	})
	if err := SaveConfig(OAuthSettings, `{"github":{"clientSecret":"first"}}`); err != nil {
		t.Fatal(err)
	}
	calls := 0
	err := UpdateOAuthConfig(func(c OAuthSettingsConfig) (OAuthSettingsConfig, error) {
		calls++
		if calls == 1 {
			if e := SaveConfig(OAuthSettings, `{"github":{"clientSecret":"rotated"}}`); e != nil {
				return c, e
			}
		}
		c.GitHub.ClientID = "updated"
		return c, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got := GetConfigByPageType(OAuthSettings, OAuthSettingsConfig{}).GitHub
	if calls != 2 || got.ClientSecret != "rotated" || got.ClientID != "updated" {
		t.Fatal("concurrent credential edit was lost")
	}
}
