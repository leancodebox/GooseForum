package api

import (
	"testing"

	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/sensitiveWord"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/sensitivewordservice"
)

func TestSensitiveWordEditPersistsOnlySelectedRule(t *testing.T) {
	db := setupAdminTopicTestDB(t)
	if err := db.AutoMigrate(&sensitiveWord.Entity{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sensitivewordservice.Refresh() })
	save := func(word sensitiveWord.Entity) sensitiveWord.Entity {
		t.Helper()
		response := SaveSensitiveWord(component.BetterRequest[SensitiveWordSaveReq]{Params: SensitiveWordSaveReq{Word: word}})
		result, ok := response.Data.Result.(component.DataMap)
		if !ok {
			t.Fatalf("save failed: %+v", response)
		}
		saved, ok := result["word"].(sensitiveWord.Entity)
		if !ok {
			t.Fatalf("missing saved rule: %+v", response)
		}
		return saved
	}
	first := save(sensitiveWord.Entity{Word: "edit-test", Action: sensitiveWord.ActionReject, Enabled: true})
	other := save(sensitiveWord.Entity{Word: "unchanged-test", Action: sensitiveWord.ActionReject, Enabled: true})
	first.Word = "edited-test"
	first.Action = sensitiveWord.ActionReplace
	first.Replacement = "replacement"
	first = save(first)
	stored, err := sensitiveWord.Get(first.Id)
	if err != nil || stored.Word != first.Word || stored.Action != first.Action || stored.Replacement != "replacement" {
		t.Fatalf("edit not persisted: %+v, %v", stored, err)
	}
	first.Replacement = ""
	first.Enabled = false
	save(first)
	stored, err = sensitiveWord.Get(first.Id)
	if err != nil || stored.Enabled || stored.Replacement != "" {
		t.Fatalf("zero values not persisted: %+v, %v", stored, err)
	}
	untouched, err := sensitiveWord.Get(other.Id)
	if err != nil || untouched.Word != other.Word || untouched.Action != other.Action || !untouched.Enabled {
		t.Fatalf("another rule changed: %+v, %v", untouched, err)
	}
}

func TestExternalModerationPageConfig(t *testing.T) {
	db := setupAdminTopicTestDB(t)
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	old := pageConfig.GetByPageType(pageConfig.SensitiveWordSettings)
	t.Cleanup(func() {
		if old.Id == 0 {
			db.Where("page_type = ?", pageConfig.SensitiveWordSettings).Delete(&pageConfig.Entity{})
		} else {
			_ = pageConfig.SaveConfig(pageConfig.SensitiveWordSettings, old.Config)
		}
		hotdataserve.PageConfigsChanged(t.Context())
	})
	settings := pageConfig.SensitiveWordConfig{Provider: "external", URL: "https://example.com/check", Token: "secret"}
	save := func(clear bool) {
		t.Helper()
		if resp := SaveSensitiveWordSettings(component.BetterRequest[SaveSensitiveWordSettingsReq]{Params: SaveSensitiveWordSettingsReq{Settings: settings, ClearToken: clear}}); resp.Data.Code != component.SUCCESS {
			t.Fatalf("save failed: %v", resp.Data.Code)
		}
	}
	save(false)
	if cfg := sensitivewordservice.Config(); !cfg.Enabled || cfg.Provider != "external" || cfg.Token != "secret" {
		t.Fatal("external settings not active")
	}
	res := GetSensitiveWordSettings(component.BetterRequest[component.Null]{}).Data.Result.(component.DataMap)
	if res["settings"].(pageConfig.SensitiveWordConfig).Token != "" || res["hasToken"] != true {
		t.Fatal("unexpected token disclosure or presence flag")
	}
	settings.Token = ""
	save(false)
	if sensitivewordservice.Config().Token != "secret" {
		t.Fatal("stored token lost")
	}
	save(true)
	if sensitivewordservice.Config().Token != "" {
		t.Fatal("stored token not cleared")
	}
	settings.Provider = "local"
	save(false)
	if sensitivewordservice.Enabled() {
		t.Fatal("local disabled setting not restored")
	}
	if err := pageConfig.SaveConfig(pageConfig.SensitiveWordSettings, `{"provider":"external","url":42}`); err != nil {
		t.Fatal(err)
	}
	hotdataserve.PageConfigsChanged(t.Context())
	if _, err := sensitivewordservice.ReviewConfig(); err == nil || !sensitivewordservice.Enabled() {
		t.Fatal("invalid settings must keep content pending")
	}

}
