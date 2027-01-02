package api

import (
	"errors"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/role"
	"github.com/leancodebox/GooseForum/app/models/forum/rolePermissionRs"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/permission"
	"github.com/leancodebox/GooseForum/app/service/themeservice"
	"gorm.io/gorm"
)

func TestRoleSaveRevokesWarmPermissionCache(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&users.EntityComplete{}, &role.Entity{}, &rolePermissionRs.Entity{}, &pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	const roleID uint64 = 980901
	const actorRoleID uint64 = 980902
	const actorID uint64 = 980903
	cleanup := func() {
		db.Unscoped().Where("role_id = ?", roleID).Delete(&rolePermissionRs.Entity{})
		db.Unscoped().Delete(&role.Entity{}, roleID)
		permission.InvalidateRole(roleID)
		db.Unscoped().Where("role_id = ?", actorRoleID).Delete(&rolePermissionRs.Entity{})
		db.Unscoped().Delete(&role.Entity{}, actorRoleID)
		db.Unscoped().Delete(&users.EntityComplete{}, actorID)
		permission.InvalidateRole(actorRoleID)
	}
	cleanup()
	t.Cleanup(cleanup)
	if err := db.Create(&role.Entity{Id: actorRoleID, RoleName: "cache-actor", Effective: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&rolePermissionRs.Entity{RoleId: actorRoleID, PermissionId: permission.Admin.Id(), Effective: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&users.EntityComplete{Id: actorID, Username: "cache-actor", Email: "cache-actor@example.test", RoleId: actorRoleID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&role.Entity{Id: roleID, RoleName: "cache-revocation", Effective: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&rolePermissionRs.Entity{RoleId: roleID, PermissionId: permission.Admin.Id(), Effective: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if !permission.CheckRole(roleID, permission.Admin) {
		t.Fatal("administrator permission was not cached")
	}
	response := RoleSave(component.BetterRequest[RoleSaveReq]{UserId: actorID, Params: RoleSaveReq{
		Id: uint(roleID), RoleName: "cache-revocation", Permissions: []uint64{permission.SiteManager.Id()},
	}})
	if response.Data.Code != component.SUCCESS {
		t.Fatalf("role save failed: %+v", response)
	}
	if permission.CheckRole(roleID, permission.Admin) {
		t.Fatal("administrator permission remained after revocation")
	}
	if !permission.CheckRole(roleID, permission.SiteManager) {
		t.Fatal("replacement permission was not loaded")
	}
	if ids := rolePermissionRs.GetRsGroupByRoleIds([]uint64{roleID})[roleID]; slices.Contains(ids, permission.Admin.Id()) || !slices.Contains(ids, permission.SiteManager.Id()) {
		t.Fatalf("batch permission query retained revoked grant: %v", ids)
	}
	response = RoleDel(component.BetterRequest[RoleSaveDel]{UserId: actorID, Params: RoleSaveDel{Id: uint(roleID)}})
	if response.Data.Code != component.SUCCESS || permission.CheckAnyRole(roleID) {
		t.Fatalf("deleted role retained permissions: %+v", response)
	}
}

func TestPublishSiteThemeUsesLatestPersistedDraft(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	before := pageConfig.GetByPageType(pageConfig.SiteTheme)
	t.Cleanup(func() {
		if before.Id == 0 {
			db.Where("page_type = ?", pageConfig.SiteTheme).Delete(&pageConfig.Entity{})
		} else {
			db.Save(&before)
		}
		hotdataserve.PageConfigsChanged(t.Context())
	})
	theme := themeservice.Defaults()
	theme.Enabled = false
	theme.Prepublish = nil
	if err := pageConfig.SaveConfig(pageConfig.SiteTheme, jsonopt.Encode(theme)); err != nil {
		t.Fatal(err)
	}
	hotdataserve.PageConfigsChanged(t.Context())
	// A second node saved a draft, but its broadcast has not reached this one.
	theme.Prepublish = &pageConfig.SiteThemePrepublish{Enabled: true, Themes: theme.Themes}
	if err := pageConfig.SaveConfig(pageConfig.SiteTheme, jsonopt.Encode(theme)); err != nil {
		t.Fatal(err)
	}
	response := PublishSiteTheme(component.BetterRequest[component.Null]{})
	if response.Data.Code != component.SUCCESS {
		t.Fatal(response)
	}
	got := pageConfig.GetConfigByPageType(pageConfig.SiteTheme, pageConfig.SiteThemeConfig{})
	if !got.Enabled || got.Prepublish != nil || !themeservice.Runtime().Enabled {
		t.Fatal("latest persisted draft was not published")
	}
}

func TestThemeAndOIDCSettingsRejectFailedWrites(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	theme := defaultconfig.GetDefaultSiteThemeConfig()
	theme.Enabled = false
	theme.Prepublish = &pageConfig.SiteThemePrepublish{Enabled: true, Themes: theme.Themes}
	cases := []struct {
		name     string
		pageType string
		config   any
		save     func() component.Response
	}{
		{"theme-save", pageConfig.SiteTheme, theme, func() component.Response {
			return SaveSiteTheme(component.BetterRequest[SaveSiteThemeReq]{Params: SaveSiteThemeReq{
				Settings: &pageConfig.SiteThemeConfig{Enabled: true, Themes: theme.Themes},
			}})
		}},
		{"theme-publish", pageConfig.SiteTheme, theme, func() component.Response {
			return PublishSiteTheme(component.BetterRequest[component.Null]{})
		}},
		{"oidc-settings", pageConfig.OIDCProvider, pageConfig.OIDCProviderSettingsConfig{Enabled: false}, func() component.Response {
			return SaveOIDCProviderSettings(component.BetterRequest[SaveOIDCProviderSettingsReq]{Params: SaveOIDCProviderSettingsReq{Enabled: true}})
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			original := pageConfig.GetByPageType(test.pageType)
			t.Cleanup(func() {
				if original.Id != 0 {
					if err := pageConfig.SaveConfig(test.pageType, original.Config); err != nil {
						t.Error(err)
					}
				} else if err := db.Where("page_type = ?", test.pageType).Delete(&pageConfig.Entity{}).Error; err != nil {
					t.Error(err)
				}
				hotdataserve.PageConfigsChanged(t.Context())
			})
			stored := jsonopt.Encode(test.config)
			if err := pageConfig.SaveConfig(test.pageType, stored); err != nil {
				t.Fatal(err)
			}
			hotdataserve.PageConfigsChanged(t.Context())
			if test.pageType == pageConfig.SiteTheme {
				hotdataserve.GetSiteThemeConfigCache()
			}
			const hook = "test:reject-theme-and-oidc-update"
			if err := db.Callback().Update().Before("gorm:update").Register(hook, func(tx *gorm.DB) {
				if tx.Statement.Table == (&pageConfig.Entity{}).TableName() {
					tx.AddError(errors.New("injected settings update failure"))
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Callback().Update().Remove(hook) })
			response := test.save()
			if response.Data.Code != component.FAIL {
				t.Fatalf("controller swallowed write failure: %+v", response)
			}
			if actual := pageConfig.GetByPageType(test.pageType); actual.Config != stored {
				t.Fatalf("failed write changed settings: %s", actual.Config)
			}
			if test.pageType == pageConfig.SiteTheme {
				if actual := hotdataserve.GetSiteThemeConfigCache(); jsonopt.Encode(actual) != stored {
					t.Fatalf("failed write changed warm theme cache: %+v", actual)
				}
			}
		})
	}
}

func TestPageConfigSaveRefreshesWarmCache(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	original := pageConfig.GetByPageType(pageConfig.SiteSettings)
	t.Cleanup(func() {
		if original.Id != 0 {
			if err := pageConfig.SaveConfig(pageConfig.SiteSettings, original.Config); err != nil {
				t.Error(err)
			}
		} else {
			db.Unscoped().Where("page_type = ?", pageConfig.SiteSettings).Delete(&pageConfig.Entity{})
		}
		hotdataserve.PageConfigsChanged(t.Context())
	})
	before := pageConfig.SiteSettingsConfig{SiteName: "before-cache-save"}
	if err := pageConfig.SaveConfig(pageConfig.SiteSettings, jsonopt.Encode(before)); err != nil {
		t.Fatal(err)
	}
	hotdataserve.PageConfigsChanged(t.Context())
	if got := hotdataserve.GetSiteSettingsConfigCache(); got.SiteName != before.SiteName {
		t.Fatalf("warm config = %+v", got)
	}
	if got := hotdataserve.MaxConcurrentEventPolls(); got != pageConfig.DefaultMaxConcurrentEventPolls {
		t.Fatalf("legacy site poll limit = %d", got)
	}
	after := pageConfig.SiteSettingsConfig{MaxConcurrentEventPolls: 2048, SiteName: "after-cache-save", DefaultLocale: "it"}
	response := savePageConfig(pageConfig.SiteSettings, after)
	if response.Data.Code != component.SUCCESS {
		t.Fatalf("config save failed: %+v", response)
	}
	if got := hotdataserve.GetSiteSettingsConfigCache(); got.SiteName != after.SiteName || hotdataserve.MaxConcurrentEventPolls() != after.MaxConcurrentEventPolls {
		t.Fatalf("config remained stale after save: %+v", got)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	c.Request.Header.Set("Accept-Language", "nl-NL")
	if lang := component.RequestLang(c); lang != "it" {
		t.Fatalf("site default after save = %q", lang)
	}
	const hook = "test:reject-page-config-update"
	if err := db.Callback().Update().Before("gorm:update").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table == (&pageConfig.Entity{}).TableName() {
			tx.AddError(errors.New("injected config update failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Update().Remove(hook) })
	response = savePageConfig(pageConfig.SiteSettings, before)
	if response.Data.Code != component.FAIL {
		t.Fatalf("failed write reported success: %+v", response)
	}
	if got := hotdataserve.GetSiteSettingsConfigCache(); got.SiteName != after.SiteName || hotdataserve.MaxConcurrentEventPolls() != after.MaxConcurrentEventPolls {
		t.Fatalf("failed write changed cached config: %+v", got)
	}
	if got := pageConfig.GetByPageType(pageConfig.SiteSettings); got.Config != jsonopt.Encode(after) {
		t.Fatalf("failed write changed persisted config: %+v", got)
	}
	response = SaveSiteSettings(component.BetterRequest[SaveSiteSettingsReq]{Params: SaveSiteSettingsReq{Settings: &before}})
	if response.Data.Code != component.FAIL {
		t.Fatalf("site settings controller swallowed persistence failure: %+v", response)
	}
}

func TestAnnouncementSaveUsesPersistedPublicationTime(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	before := pageConfig.GetByPageType(pageConfig.Announcement)
	t.Cleanup(func() {
		if before.Id == 0 {
			db.Where("page_type = ?", pageConfig.Announcement).Delete(&pageConfig.Entity{})
		} else {
			db.Save(&before)
		}
		if err := hotdataserve.PageConfigsChanged(t.Context()); err != nil {
			t.Error(err)
		}
	})
	_ = hotdataserve.GetAnnouncementConfigCache()
	remote := pageConfig.AnnouncementConfig{Enabled: true, PublishedAt: 123456, Items: []pageConfig.AnnouncementItem{{ID: "remote", Content: "Remote announcement", Enabled: true}}}
	if err := pageConfig.SaveConfig(pageConfig.Announcement, jsonopt.Encode(remote)); err != nil {
		t.Fatal(err)
	}
	input := remote
	input.PublishedAt = 0
	response := SaveAnnouncement(component.BetterRequest[SaveAnnouncementReq]{Params: SaveAnnouncementReq{Settings: &input}})
	if response.Data.Code != component.SUCCESS || hotdataserve.GetAnnouncementConfigCache().PublishedAt != remote.PublishedAt {
		t.Fatal("saving unchanged remote content changed its publication time", response)
	}
}
