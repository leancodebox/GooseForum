package hotdataserve

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

func TestPublicPageSnapshotIsolation(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	const links = pageConfig.FriendShipLinks
	before := pageConfig.GetByPageType(links)
	t.Cleanup(func() {
		if before.Id != 0 {
			db.Save(&before)
		} else {
			db.Where("page_type = ?", links).Delete(&pageConfig.Entity{})
		}
		pages.Store(nil)
	})
	if err := pageConfig.SaveConfig(links, `[{"name":"group","links":[{"name":"original"}]}]`); err != nil {
		t.Fatal(err)
	}
	if err := pageChanges.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	GetFriendLinksConfigCache()[0].Links[0].Name = "caller mutation"
	if err := pageConfig.SaveConfig(links, "{"); err != nil {
		t.Fatal(err)
	}
	if err := pageChanges.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := GetFriendLinksConfigCache()[0].Links[0].Name; got != "original" {
		t.Fatalf("previous snapshot changed: %q", got)
	}
	pages.Store(nil)
	if err := pageChanges.Refresh(t.Context()); err != nil {
		t.Fatalf("cold startup: %v", err)
	}
	if !reflect.DeepEqual(GetFriendLinksConfigCache(), defaultconfig.GetDefaultFriendLinksConfig()) {
		t.Fatal("missing default after cold startup")
	}
	if err := pageConfig.SaveConfig(links, `[{"name":"repaired"}]`); err != nil {
		t.Fatal(err)
	}
	if err := PageConfigsChanged(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := GetFriendLinksConfigCache()[0].Name; got != "repaired" {
		t.Fatalf("repair: %s", got)
	}
}

func TestRuntimeRetriesAndOnlyAppliesChangedDependencies(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	before := pageConfig.GetByPageType(pageConfig.SiteSettings)
	savedEffects := effects
	effects = nil
	t.Cleanup(func() {
		effects = savedEffects
		pages.Store(nil)
		if before.Id == 0 {
			db.Where("page_type = ?", pageConfig.SiteSettings).Delete(&pageConfig.Entity{})
		} else {
			db.Save(&before)
		}
	})
	var calls int
	failed := errors.New("runtime unavailable")
	OnPageConfigChange(func(ctx context.Context) error {
		calls++
		if calls == 1 {
			return failed
		}
		if GetSiteSettingsConfigCache().SiteUrl != "https://one.example" && calls == 2 {
			t.Error("runtime saw stale snapshot")
		}
		return nil
	}, SiteURL)
	save := func(raw string) {
		t.Helper()
		if err := pageConfig.SaveConfig(pageConfig.SiteSettings, raw); err != nil {
			t.Fatal(err)
		}
	}
	refresh := func() {
		t.Helper()
		if err := pageChanges.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	save(`{"siteUrl":"https://one.example"}`)
	if err := pageChanges.Refresh(t.Context()); !errors.Is(err, failed) {
		t.Fatalf("apply error: %v", err)
	}
	refresh()
	save(`{"siteUrl":"https://one.example","siteName":"updated"}`)
	refresh()
	if calls != 2 || GetSiteSettingsConfigCache().SiteName != "updated" {
		t.Fatal("unrelated site field reloaded authentication or remained stale")
	}
	save(`{"siteUrl":"https://two.example"}`)
	refresh()
	if calls != 3 {
		t.Fatalf("runtime reloads: %d", calls)
	}
}

func TestSnapshotIncludesUnregisteredPageType(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	metadata := []string{pageConfig.Migration, pageConfig.Version, pageConfig.TrustSettingsBeforeSharedCooldown}
	for _, kind := range metadata {
		row := pageConfig.Entity{PageType: kind}
		if result := db.Where("page_type = ?", kind).FirstOrCreate(&row); result.Error != nil {
			t.Fatal(result.Error)
		} else if result.RowsAffected == 1 {
			t.Cleanup(func() {
				if err := db.Delete(&row).Error; err != nil {
					t.Error(err)
				}
			})
		}
	}
	const key = "snapshot-test-unregistered"
	t.Cleanup(func() {
		db.Where("page_type = ?", key).Delete(&pageConfig.Entity{})
		pages.Store(nil)
	})
	if err := pageConfig.SaveConfig(key, "opaque value"); err != nil {
		t.Fatal(err)
	}
	if err := PageConfigsChanged(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := db.Where("page_type = ?", key).Delete(&pageConfig.Entity{}).Error; err != nil {
		t.Fatal(err)
	}
	for _, kind := range metadata {
		if _, found := RawPageConfig(kind); found {
			t.Fatalf("metadata %q entered the business snapshot", kind)
		}
	}
	if value, ok := RawPageConfig(key); !ok || value != "opaque value" {
		t.Fatalf("snapshot value = %q, found = %t", value, ok)
	}
	if err := PageConfigsChanged(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := RawPageConfig(key); ok {
		t.Fatal("deleted page type remained after refresh")
	}
}
