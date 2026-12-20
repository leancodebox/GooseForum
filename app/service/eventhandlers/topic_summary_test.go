package eventhandlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/sensitiveWord"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/aiservice"
	"github.com/leancodebox/GooseForum/app/service/sensitivewordservice"
	"github.com/leancodebox/GooseForum/app/service/topicsummaryservice"
)

func TestTopicSummary(t *testing.T) {
	db := dbconnect.Connect()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(db.AutoMigrate(&topics.Entity{}, &posts.Entity{}, &accessGroups.Entity{}, &categoryGroupPermissions.Entity{}, &pageConfig.Entity{}))
	key := accessGroups.SystemKeyEveryone
	group := accessGroups.Entity{SystemKey: &key}
	check(db.Create(&group).Error)
	registeredKey := accessGroups.SystemKeyRegistered
	registered := accessGroups.Entity{SystemKey: &registeredKey}
	check(db.Create(&registered).Error)
	grant := categoryGroupPermissions.Entity{CategoryId: 42, AccessGroupId: group.Id, PermissionLevel: categoryGroupPermissions.PermissionRead}
	check(db.Create(&grant).Error)
	topic := topics.Entity{MainCategoryId: 42, Status: 1, ModerationVersion: 2, Excerpt: "local"}
	check(db.Create(&topic).Error)
	post := posts.Entity{TopicId: topic.Id, PostNo: 1, ModerationVersion: 3, Content: "中文测试内容，后面不发送"}
	check(db.Create(&post).Error)
	check(db.Model(&topic).UpdateColumn("first_post_id", post.Id).Error)
	t.Cleanup(func() {
		db.Unscoped().Delete(&topic)
		db.Unscoped().Delete(&post)
		db.Delete(&grant)
		db.Delete(&group)
		db.Delete(&registered)
		db.Where("page_type IN ?", []string{pageConfig.AISettings, pageConfig.TopicSummarySettings}).Delete(&pageConfig.Entity{})
		_ = hotdataserve.PageConfigsChanged(t.Context())
	})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string
			Messages []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "test" || len(req.Messages) != 2 || req.Messages[1].Content != "中文测试内容" {
			t.Errorf("unexpected input: %+v", req)
		}
		switch calls.Add(1) {
		case 1:
			http.Error(w, "failure", http.StatusServiceUnavailable)
			return
		case 3:
			// A concurrent edit with the same excerpt must still invalidate the result.
			if err := db.Model(&posts.Entity{}).Where("id = ?", post.Id).UpdateColumn("moderation_version", 4).Error; err != nil {
				t.Error(err)
			}
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"模型\n摘要超长"}}]}`))
	}))
	defer server.Close()
	config, err := aiservice.Settings()
	check(err)
	config.Enabled = true
	config.Default = &aiservice.ModelRef{ProviderID: "one", ModelID: "test"}
	config.Providers = []aiservice.Provider{{ID: "one", Name: "Test", Enabled: true, Protocol: aiservice.ChatCompletions, BaseURL: server.URL, Timeout: 5, Concurrency: 1, RPM: 60, Proxy: aiservice.Proxy{Mode: "direct"}, Models: []aiservice.Model{{ID: "test", Enabled: true, MaxTokens: 100}}}}
	config.Providers[0].Retries = 2
	check(aiservice.Save(config))
	check(hotdataserve.PageConfigsChanged(t.Context()))
	settings, err := topicsummaryservice.Settings()
	check(err)
	settings.Method = topicsummaryservice.Model
	storedAI, err := aiservice.Settings()
	check(err)
	settings.ModelRevision = storedAI.Revision
	settings.MinLength, settings.TargetLength, settings.MaxInput = 5, 5, 6
	check(topicsummaryservice.Save(settings))
	check(hotdataserve.PageConfigsChanged(t.Context()))
	event := TopicSummaryRequestedEvent{Revision: topicsummaryservice.CurrentVersion(), Source: topics.ExcerptSource{TopicID: topic.Id, TopicVersion: 2, PostID: post.Id, PostVersion: 3, CategoryID: 42}}
	run := func(wantCalls int32, wantExcerpt string) {
		t.Helper()
		check(handleTopicSummaryRequested(t.Context(), &event))
		got := topics.Get(topic.Id)
		if calls.Load() != wantCalls || got.Excerpt != wantExcerpt || !got.UpdatedAt.Equal(topic.UpdatedAt) {
			t.Fatalf("calls=%d excerpt=%q updated=%v (was %v)", calls.Load(), got.Excerpt, got.UpdatedAt, topic.UpdatedAt)
		}
	}
	for _, change := range []struct {
		row              any
		field            string
		hidden, restored any
	}{
		{&topic, "status", 0, 1},
		{&topic, "moderation_status", "pending", "approved"},
		{&topic, "moderation_version", 3, 2},
		{&topic, "main_category_id", 43, 42},
		{&topic, "first_post_id", post.Id + 1, post.Id},
		{&topic, "deleted_at", topic.CreatedAt, nil},
		{&post, "moderation_status", "rejected", "approved"},
		{&post, "process_status", 1, 0},
		{&post, "deleted_at", topic.CreatedAt, nil},
		{&post, "post_no", 2, 1},
	} {
		check(db.Unscoped().Model(change.row).UpdateColumn(change.field, change.hidden).Error)
		body, err := posts.GetExcerptBody(t.Context(), event.Source)
		check(err)
		updated, err := posts.UpdateTopicExcerpt(t.Context(), event.Source, "stale")
		check(err)
		if body.Content != "" || updated {
			t.Fatalf("stale excerpt source accepted after changing %T.%s", change.row, change.field)
		}
		check(db.Unscoped().Model(change.row).UpdateColumn(change.field, change.restored).Error)
	}
	content := post.Content
	check(db.Model(&post).UpdateColumn("content", "短篇正文").Error)
	run(0, "local")
	check(db.Model(&post).UpdateColumn("content", content).Error)
	event.Source.CategoryID = 43
	check(db.Model(&topic).UpdateColumn("main_category_id", 43).Error)
	run(0, "local")
	event.Source.CategoryID = 42
	check(db.Model(&topic).UpdateColumn("main_category_id", 42).Error)
	run(1, "local")
	event.Revision, event.Text = topicsummaryservice.PrepareText(&content)
	if event.Text != string([]rune(content)[:6]) {
		t.Fatal("unexpected prepared text", event.Text)
	}
	run(2, "模型 摘要")
	check(db.Model(&topic).UpdateColumn("excerpt", "local").Error)
	run(3, "local")
	run(3, "local")

	event.Source.PostVersion = 4
	// A failed write must be acknowledged so the bus cannot repeat the paid call.
	check(db.Exec("CREATE TRIGGER fail_summary BEFORE UPDATE OF excerpt ON topics BEGIN SELECT RAISE(ABORT, 'summary write failed'); END").Error)
	t.Cleanup(func() { db.Exec("DROP TRIGGER IF EXISTS fail_summary") })
	run(4, "local")
	check(db.Exec("DROP TRIGGER fail_summary").Error)

	check(db.AutoMigrate(&sensitiveWord.Entity{}))
	word := sensitiveWord.Entity{Word: "模型", Action: sensitiveWord.ActionReject, Enabled: true}
	check(sensitiveWord.Save(&word))
	t.Cleanup(func() {
		db.Delete(&word)
		db.Where("page_type = ?", pageConfig.SensitiveWordSettings).Delete(&pageConfig.Entity{})
		_ = sensitivewordservice.Refresh()
	})
	check(pageConfig.SaveConfig(pageConfig.SensitiveWordSettings, `{"enabled":true}`))
	check(hotdataserve.PageConfigsChanged(t.Context()))
	check(sensitivewordservice.Refresh())
	run(5, "local")
	word.Action, word.Replacement = sensitiveWord.ActionReplace, "安全"
	check(sensitiveWord.Save(&word))
	check(sensitivewordservice.Refresh())
	run(6, "安全 摘要")
}
