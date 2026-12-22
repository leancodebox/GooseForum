package oneboxservice

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/db4fileconnect"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroupMembers"
	"github.com/leancodebox/GooseForum/app/models/forum/accessGroups"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/categoryGroupPermissions"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/datamigration"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
)

type fakeSite struct{ hits, images atomic.Int32 }

func (s *fakeSite) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Path == "/cover.png" {
		s.images.Add(1)
		var buf bytes.Buffer
		_ = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 500, 250)))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(&buf)}, nil
	}
	s.hits.Add(1)
	head := "<head><title>Go guide</title>"
	if req.URL.Path == "/worker" || req.URL.Path == "/promote" {
		head += `<meta property="og:image" content="/cover.png">`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(head + "</head>"))}, nil
}

func TestPublicWorker(t *testing.T) {
	resetBudget(t)
	if err := thumbnails.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := drafts.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	files := db4fileconnect.Connect()
	if err := files.AutoMigrate(&filedata.Entity{}); err != nil {
		t.Fatal(err)
	}
	if err := filestorage.Configure(filestorage.NewDatabaseStore()); err != nil {
		t.Fatal(err)
	}
	fileCount := func() int64 {
		var n int64
		if err := files.Model(&filedata.Entity{}).Where("name LIKE ?", "onebox/%").Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		return n
	}
	initial := fileCount()
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}, &category.Entity{}, &accessGroups.Entity{}, &accessGroupMembers.Entity{}, &categoryGroupPermissions.Entity{}, &topics.Entity{}, &posts.Entity{}); err != nil {
		t.Fatal(err)
	}
	original := hotdataserve.GetPostingSettingsConfigCache()
	cfg := original
	cfg.Onebox = testPolicy().OneboxSettings
	if err := pageConfig.SavePostingConfig(cfg, nil); err != nil {
		t.Fatal(err)
	}
	hotdataserve.ClearPostingSettingsConfigCache()
	defer func() { pageConfig.SavePostingConfig(original, nil); hotdataserve.ClearPostingSettingsConfigCache() }()
	cat := category.Entity{Name: "Worker"}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&cat)
	if result := datamigration.BackfillAccessControlDefaultsWithDB(db); result.Failed > 0 {
		t.Fatal(result)
	}
	accesscontrol.InvalidateSystemGroups()
	defer db.Delete(&categoryGroupPermissions.Entity{}, "category_id = ?", cat.Id)
	topic := topics.Entity{Status: 1, MainCategoryId: cat.Id, CategoryIds: []uint64{cat.Id}}
	if err := db.Create(&topic).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&topic)
	localURL := fmt.Sprintf("https://forum.test/p/post/%d", topic.Id)
	_, localLinks := testPolicy().parse(markdown2html.PostMarkdownToHTML(localURL))
	if len(localLinks) != 1 || localLinks[0].topicID != topic.Id || len(localRows(0, localLinks)) != 1 {
		t.Fatal("visible forum topic not resolved")
	}
	if err := db.Model(&topic).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if len(localRows(0, localLinks)) != 0 {
		t.Fatal("draft visible through internal link")
	}
	if err := db.Model(&topic).Update("status", 1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&users.EntityComplete{}); err != nil {
		t.Fatal(err)
	}
	author := users.EntityComplete{Username: "onebox-editor"}
	if err := db.Create(&author).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&author)
	post := posts.Entity{TopicId: topic.Id, UserId: author.Id, PostNo: 1, Content: "https://go.dev/worker"}
	post.RenderedHTML = markdown2html.PostMarkdownToHTML(post.Content)
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Unscoped().Delete(&post)
	_, links := settings().parse(post.RenderedHTML)
	if len(links) != 1 {
		t.Fatal("settings", settings(), post.RenderedHTML)
	}
	old := client.Transport
	site := &fakeSite{}
	client.Transport = &budgetTransport{base: site}
	defer func() { client.Transport = old }()
	task := job{post.Id, post.ModerationVersion}
	stale := job{post.Id, post.ModerationVersion + 1}

	stale.run()
	db.Model(&topic).Update("status", 0)
	task.run()
	db.Model(&topic).Update("status", 1)
	db.Model(&post).Update("moderation_status", "pending")
	task.run()
	db.Model(&post).Update("moderation_status", "approved")
	if site.hits.Load() != 0 {
		t.Fatal("fetched stale, draft or pending post")
	}
	var wg sync.WaitGroup
	for _, only := range []bool{true, false} {
		draft := Preview(t.Context(), post.UserId, post.RenderedHTML, only, "en", 0)
		if !strings.Contains(draft, "data:image/jpeg;base64,") || fileCount() != initial || len(posts.Get(post.Id).LinkPreviews) != 0 {
			t.Fatal("draft cover missing or persisted early")
		}
	}
	second := Preview(t.Context(), post.UserId+1, post.RenderedHTML, true, "en", 0)
	if !strings.Contains(second, "Go guide") || site.hits.Load() != 1 || site.images.Load() != 1 {
		t.Fatal("second author did not reuse public metadata and local thumbnail")
	}
	for range 4 {
		wg.Go(task.run)
	}
	wg.Wait()
	if site.hits.Load() != 1 {
		t.Fatalf("got %d requests, want 1", site.hits.Load())
	}
	post = posts.Get(post.Id)
	body := Renderer(&topic, nil, 0)(&post)
	if len(post.LinkPreviews) != 1 || fileCount() != initial+1 || site.images.Load() != 1 || !strings.Contains(body, "onebox/") || strings.Contains(body, "base64,") {
		t.Fatalf("cover not persisted: %s", body)
	}
	defer files.Where("name = ?", "onebox/"+strings.Split(post.LinkPreviews[0].Cover, "onebox/")[1]).Delete(&filedata.Entity{})
	if !strings.Contains(body, "Go guide") {
		t.Fatalf("missing snapshot %+v: %s", post.LinkPreviews, body)
	}
	if err := drafts.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	if html := EditorCards(&topic, &post, post.UserId); !strings.Contains(html, post.LinkPreviews[0].Cover) {
		t.Fatalf("missing edit seed: %s", html)
	}
	for _, only := range []bool{true, false} {
		html := Preview(t.Context(), post.UserId, post.RenderedHTML, only, "en", post.Id)
		if !strings.Contains(html, post.LinkPreviews[0].Cover) || site.hits.Load() != 1 || site.images.Load() != 1 {
			t.Fatalf("cold edit did not use stored cover: %s", html)
		}
	}
	if html := Preview(t.Context(), post.UserId+1, post.RenderedHTML, true, "en", post.Id); html != "" || site.hits.Load() != 1 {
		t.Fatalf("non-owner accessed edit preview: %s", html)
	}
	topic.MainCategoryId = 99999999
	if Renderer(&topic, nil, 0)(&post) != post.RenderedHTML {
		t.Fatal("private topic was enhanced")
	}

	edit := func(content string) {
		t.Helper()
		version := post.ModerationVersion
		post.ModerationVersion++
		post.Content = content
		post.RenderedHTML = markdown2html.PostMarkdownToHTML(content)
		Retain(&post)
		if err := posts.SaveReviewed(&post, version); err != nil {
			t.Fatal(err)
		}
		task = job{post.Id, post.ModerationVersion}
	}
	edit("Edited\n\nhttps://go.dev/worker#part")
	task.run()
	if site.hits.Load() != 1 {
		t.Fatal("refetched unchanged link")
	}
	mixed := markdown2html.PostMarkdownToHTML("https://go.dev/worker\n\nhttps://go.dev/second")
	if html := Preview(t.Context(), post.UserId, mixed, true, "en", post.Id); strings.Count(html, "Go guide") != 2 || site.hits.Load() != 2 {
		t.Fatalf("expected exactly one new fetch: %s", html)
	}
	edit("https://go.dev/worker\n\nhttps://go.dev/second")
	Preview(t.Context(), post.UserId, mixed, true, "en", post.Id)
	if site.hits.Load() != 2 {
		t.Fatal("backfilled an old URL without a snapshot")
	}
	before := posts.Get(post.Id)
	task.run()
	post = posts.Get(post.Id)
	if len(post.LinkPreviews) != 2 || site.hits.Load() != 2 || !post.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("unexpected update: %+v, hits %d", post, site.hits.Load())
	}
	edit("See https://go.dev/promote")
	task.run()
	post = posts.Get(post.Id)
	if len(post.LinkPreviews) != 1 || !post.LinkPreviews[0].InlineOnly || site.images.Load() != 1 {
		t.Fatal("inline link fetched a cover")
	}
	edit("https://go.dev/promote")
	task.run()
	post = posts.Get(post.Id)
	if len(post.LinkPreviews) != 1 || post.LinkPreviews[0].InlineOnly || post.LinkPreviews[0].Cover == "" || site.images.Load() != 1 || site.hits.Load() != 3 {
		t.Fatal("converting an inline link to a card should reuse metadata and the cached thumbnail")
	}
	defer files.Where("name = ?", "onebox/"+strings.Split(post.LinkPreviews[0].Cover, "onebox/")[1]).Delete(&filedata.Entity{})
	previous := post
	edit("No URLs")
	if err := posts.SaveLinkPreviewsWithDB(db, post.Id, previous.ModerationVersion, previous.LinkPreviews); err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Model(&posts.Entity{}).Where("id = ? AND link_previews IS NULL", post.Id).Count(&count)
	if count != 1 {
		t.Fatal("old snapshots survived removal or stale write")
	}

	resetBudget(t)
	limits := pageConfig.DefaultOneboxLimits()
	limits.AuthorPerMinute, limits.HostPerMinute, limits.GlobalPerMinute, limits.Concurrency = 1, 1, 2, 1
	cfg.Onebox.Limits = &limits
	if err := pageConfig.SavePostingConfig(cfg, nil); err != nil {
		t.Fatal(err)
	}
	hotdataserve.ClearPostingSettingsConfigCache()
	now := time.Now()
	ctx := t.Context()
	if !allow(ctx, 42, now) || allow(ctx, 42, now) || !take(ctx, "a.test", now) || take(ctx, "a.test", now) ||
		!take(ctx, "b.test", now) || take(ctx, "c.test", now) {
		t.Fatal("saved quotas did not take effect")
	}
	_, fresh := settings().parse(markdown2html.PostMarkdownToHTML("https://go.dev/busy"))
	if len(fresh) != 1 || capture(43, fresh[0]).failure != "oneboxBusy" {
		t.Fatal("exhausted global budget did not block a new link")
	}
	resetBudget(t)
	if capture(44, fresh[0]).row.Title != "Go guide" {
		t.Fatal("local rate limit was cached as a remote failure")
	}
	release, err := acquireSlot(ctx, "a.test")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if next, err := acquireSlot(ctx, "b.test"); err == nil {
		next()
		t.Fatal("concurrency limit ignored")
	}
}
