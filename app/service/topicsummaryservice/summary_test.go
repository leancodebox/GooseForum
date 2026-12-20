package topicsummaryservice

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/aiservice"
)

func setupSettings(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("page_type IN ?", []string{pageConfig.AISettings, pageConfig.TopicSummarySettings}).Delete(&pageConfig.Entity{})
		_ = hotdataserve.PageConfigsChanged(t.Context())
	})
}
func refresh(t *testing.T) {
	t.Helper()
	if err := hotdataserve.PageConfigsChanged(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestExternalWithoutAI(t *testing.T) {
	setupSettings(t)
	var calls atomic.Int32
	connections := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		connections <- r.RemoteAddr
		var fields map[string]any
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer saved-token" || json.NewDecoder(r.Body).Decode(&fields) != nil || len(fields) != 2 || fields["content"] != "中文测试正文" || fields["maxLength"] != float64(4) {
			t.Error("unexpected summary request", fields)
		}
		_, _ = w.Write([]byte(`{"summary":"生成摘要超长"}`))
	}))
	defer server.Close()
	c, err := Settings()
	if err != nil || c.Method != Local || c.MinLength != 500 || c.TargetLength != 150 || c.MaxInput != 8000 || c.Prompt != defaultSummaryPrompt {
		t.Fatal("defaults", c, err)
	}
	c.Method, c.URL, c.Token = External, server.URL, "saved-token"
	c.MinLength, c.TargetLength, c.MaxInput = 5, 4, 6
	if err = Save(c); err != nil {
		t.Fatal(err)
	}
	refresh(t)
	if err = Save(c); !errors.Is(err, changed) {
		t.Fatal("stale settings accepted")
	}
	c, err = Settings()
	if err != nil || c.Token != "" || !c.HasToken {
		t.Fatal("token redaction failed")
	}
	v := CurrentVersion()
	if v.AI != 0 || v.Summary == 0 {
		t.Fatal(v)
	}
	for _, short := range []string{"", "短正文"} {
		if revision, _ := PrepareText(&short); revision != (Version{}) {
			t.Fatal("queued a short topic")
		}
	}
	text, err := Generate(t.Context(), v, "中文测试正文超过上限", 0)
	if err != nil || text != "生成摘要" {
		t.Fatal(text, err)
	}
	c.MinLength, c.MaxInput = 500, 8000
	result, err := Preview(t.Context(), c, "中文测试正文")
	if err != nil || result.Summary != "生成摘要" || result.Length != 4 || CurrentVersion() != v {
		t.Fatal(result, err)
	}
	if <-connections != <-connections {
		t.Fatal("saved external endpoint did not reuse its connection")
	}
	c.URL += "/other"
	if _, err = Preview(t.Context(), c, "中文测试正文"); err == nil {
		t.Fatal("forwarded token to a new URL")
	}
	c.ClearToken = true
	c.Method = Local
	if err = Save(c); err != nil {
		t.Fatal(err)
	}
	refresh(t)
	if text, err = Generate(t.Context(), v, "中文测试正文", 0); err != nil || text != "" || calls.Load() != 2 {
		t.Fatal("outdated generation", text, err)
	}
}

func TestLegacyModelSettings(t *testing.T) {
	setupSettings(t)
	raw := `{"revision":7,"enabled":true,"defaultModel":{"providerId":"one","modelId":"demo"},"providers":[{"id":"one","name":"test","enabled":true,"protocol":"chat","baseUrl":"https://example.org","proxy":{"mode":"direct"},"timeout":5,"concurrency":1,"rpm":60,"models":[{"id":"demo","enabled":true,"maxTokens":256}]}],"summary":{"enabled":true,"minLength":12,"maxInput":400,"targetLength":80,"prompt":"Legacy prompt","model":{"providerId":"one","modelId":"demo"}}}`
	if err := pageConfig.SaveConfig(pageConfig.AISettings, raw); err != nil {
		t.Fatal(err)
	}
	refresh(t)
	if CurrentVersion().AI != 7 {
		t.Fatal("legacy version not loaded")
	}
	ai, err := aiservice.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if ValidateModelChange(aiservice.Config{}) == nil {
		t.Fatal("allowed deleting model in use")
	}
	if err = aiservice.Save(ai); err != nil {
		t.Fatal(err)
	}
	refresh(t)
	c, err := Settings()
	if err != nil || c.Method != Model || c.Prompt != "Legacy prompt" || c.MinLength != 12 || c.Model == nil || c.Model.ModelID != "demo" {
		t.Fatal(c, err)
	}
	c.ModelRevision = ai.Revision
	if _, err = Preview(t.Context(), c, "stale model selection"); !errors.Is(err, changed) {
		t.Fatalf("stale model preview: %v", err)
	}
	if err = Save(c); !errors.Is(err, changed) {
		t.Fatalf("stale model save: %v", err)
	}
	c.Method = Local
	if err = Save(c); err != nil {
		t.Fatal(err)
	}
	refresh(t)
	if CurrentVersion() != (Version{}) || ValidateModelChange(aiservice.Config{}) != nil {
		t.Fatal("legacy settings still active")
	}
}
