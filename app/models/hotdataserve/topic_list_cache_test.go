package hotdataserve

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/solutions"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"gorm.io/gorm"
)

func TestTopicListCacheReadsTopics(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&topics.Entity{}, &category.Entity{}, &topicCategoryIndex.Entity{}, &users.EntityComplete{}); err != nil {
		t.Fatalf("migrate topic list cache tables: %v", err)
	}
	conn.Where("1 = 1").Delete(&topics.Entity{})
	conn.Where("1 = 1").Delete(&category.Entity{})
	conn.Where("1 = 1").Delete(&topicCategoryIndex.Entity{})
	conn.Where("1 = 1").Delete(&users.EntityComplete{})

	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	conn.Create(&users.EntityComplete{Id: 1, Username: "author"})
	conn.Create(&category.Entity{Id: 3, Name: "General", Slug: "general"})
	ClearCategoryCache()
	conn.Create(&topics.Entity{
		Id:             10,
		Title:          "topic title",
		Excerpt:        "topic excerpt",
		FirstImageURL:  "/a.png",
		CategoryIds:    []uint64{3},
		MainCategoryId: 3,
		UserId:         1,
		Status:         1,
		ProcessStatus:  0,
		ReplyCount:     2,
		ViewCount:      9,
		PinWeight:      7,
		Posters:        []topics.Poster{{UserID: 1}},
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	conn.Create(&topicCategoryIndex.Entity{TopicId: 10, CategoryId: 3, Effective: 1})

	const callback = "test:topics_unavailable"
	unavailable := errors.New("topics unavailable")
	if err := conn.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "topics" {
			tx.AddError(unavailable)
		}
	}); err != nil {
		t.Fatal(err)
	}
	_, homeErr := (TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{3}, Audience: "public", Filter: "all"}).Get(t.Context())
	_, catErr := (TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{3}, CategoryID: 3, Audience: "public", Filter: "all"}).Get(t.Context())
	if err := conn.Callback().Query().Remove(callback); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(homeErr, unavailable) || !errors.Is(catErr, unavailable) {
		t.Fatalf("home=%v category=%v", homeErr, catErr)
	}
	var page TopicSimpleVoPage
	if total, qa := measureReads(t, "ordinary home cold", func() {
		var err error
		page, err = (TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{3}, Audience: "public", Filter: "all"}).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
	}); total > 3 || qa != 0 {
		t.Fatalf("ordinary home cold: got %d SELECTs (%d on Q&A tables)", total, qa)
	}
	if n, _ := measureReads(t, "ordinary home cached", func() {
		(TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{3}, Audience: "public", Filter: "all"}).Get(t.Context())
	}); n != 0 {
		t.Fatal("cached list queried database")
	}
	if len(page.Topics) != 1 {
		t.Fatalf("latest topics len=%d, want 1", len(page.Topics))
	}
	item := page.Topics[0]
	if item.Id != 10 || item.Title != "topic title" || item.Description != "topic excerpt" || item.Categories[0] != "General" {
		t.Fatalf("topic list item mismatch: %#v", item)
	}

	var categoryPage TopicSimpleVoPage
	if total, qa := measureReads(t, "ordinary category", func() {
		var err error
		categoryPage, err = (TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{3}, CategoryID: 3, Audience: "public", Filter: "all"}).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
	}); total > 3 || qa != 0 {
		t.Fatalf("ordinary category: got %d SELECTs (%d on Q&A tables)", total, qa)
	}
	if len(categoryPage.Topics) != 1 || categoryPage.Topics[0].Id != 10 {
		t.Fatalf("category topic page=%#v, want topic 10", categoryPage.Topics)
	}
	// Category 3 is browsed as an auxiliary tag by a viewer who cannot read the
	// topic's main category: the listing must stay empty.
	hiddenPage, err := (TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{4}, CategoryID: 3}).Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(hiddenPage.Topics) != 0 {
		t.Fatalf("auxiliary listing leaked topics: %#v", hiddenPage.Topics)
	}
	if err := conn.AutoMigrate(&solutions.Solution{}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Create(&category.Entity{Id: 4, Name: "Support", CategoryType: category.Question}).Error; err != nil {
		t.Fatal(err)
	}
	ClearCategoryCache()
	for _, id := range []uint64{11, 12} {
		if err := conn.Create(&topics.Entity{Id: id, UserId: 1, MainCategoryId: 4, Status: 1}).Error; err != nil {
			t.Fatal(err)
		}
		if err := conn.Create(&topicCategoryIndex.Entity{TopicId: id, CategoryId: 3, Effective: 1}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := conn.Create(&solutions.Solution{TopicID: 11}).Error; err != nil {
		t.Fatal(err)
	}
	ClearTopicListCache()
	load := func(filter string) TopicSimpleVoPage {
		p, err := (TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{3, 4}, Audience: "public", Filter: filter}).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, n := measureReads(t, "mixed home cold", func() { page = load("all") }); n != 1 {
		t.Fatalf("mixed page used %d Q&A queries", n)
	}
	if n, _ := measureReads(t, "mixed home cached", func() { load("all") }); n != 0 {
		t.Fatalf("cached mixed page used %d queries", n)
	}
	if _, n := measureReads(t, "hot list without solution status", func() {
		(TopicListQuery{Page: 1, Sort: "hot", Readable: []uint64{3, 4}, Audience: "public"}).Get(t.Context())
	}); n != 0 {
		t.Fatal("list without solution status read Q&A tables")
	}
	for filter, id := range map[string]uint64{"discussion": 10, "solved": 11, "unsolved": 12} {
		p, err := (TopicListQuery{Page: 1, Sort: "latest", Readable: []uint64{3, 4}, CategoryID: 3, Filter: filter}).Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, filtered := range []TopicSimpleVoPage{load(filter), p} {
			if len(filtered.Topics) != 1 || filtered.Topics[0].Id != id {
				t.Fatalf("wrong results for %s: %+v", filter, filtered)
			}
		}
	}

}

func TestCategoryCacheReadsCleanCategories(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&category.Entity{}); err != nil {
		t.Fatalf("migrate category cache tables: %v", err)
	}
	conn.Unscoped().Delete(&category.Entity{}, 980003)

	conn.Create(&category.Entity{Id: 980003, Name: "Clean", Slug: "clean", Sort: 9})
	ClearCategoryCache()
	categories := GetCategory()
	if len(categories) == 0 {
		t.Fatal("categories empty, want clean category")
	}
	if got := CategoryMap()[980003]; got == nil || got.Name != "Clean" {
		t.Fatalf("category map item=%#v, want Clean", got)
	}
}

func TestCategoryRefreshKeepsLastGoodSnapshot(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&category.Entity{}); err != nil {
		t.Fatal(err)
	}
	item := category.Entity{Id: 980004, Name: "Counts", TopicCount: 1}
	if err := conn.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Delete(&item); ClearCategoryCache() })
	ClearCategoryCache()
	old := GetCleanCategoryById(item.Id)
	if old == nil || old.TopicCount != 1 {
		t.Fatal("initial category missing")
	}
	if err := conn.Model(&item).Update("topic_count", 3).Error; err != nil {
		t.Fatal(err)
	}
	if n, _ := measureReads(t, "category reads during pending refresh", func() {
		ClearTopicWriteCaches(true)
		ClearTopicWriteCaches(true)
		if len(GetCategory()) == 0 || CategoryMap()[item.Id] != old {
			t.Fatal("lost category before refresh")
		}
	}); n != 0 {
		t.Fatalf("category reads used %d queries", n)
	}
	if n, _ := measureReads(t, "category counts", func() {
		if err := categories.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
	}); n != 1 {
		t.Fatalf("coalesced refresh used %d queries", n)
	}
	current := GetCleanCategoryById(item.Id)
	if current == nil || current.TopicCount != 3 || old.TopicCount != 1 {
		t.Fatal("category snapshot not replaced atomically")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := categories.Refresh(ctx); err == nil || GetCleanCategoryById(item.Id) != current {
		t.Fatal("failed refresh replaced categories")
	}
}

func TestTopicWriteCacheInvalidationKeepsCategorySnapshotWhenCountsDoNotChange(t *testing.T) {
	before := categories.Load()

	topicSimpleVoCache.Clear(t.Context())
	if _, err := topicSimpleVoCache.GetOrLoad(t.Context(), "topic-page", func(context.Context) (TopicSimpleVoPage, error) { return TopicSimpleVoPage{}, nil }); err != nil {
		t.Fatal(err)
	}

	ClearTopicWriteCaches(false)

	topicLoads := 0
	topicSimpleVoCache.GetOrLoad(t.Context(), "topic-page", func(context.Context) (TopicSimpleVoPage, error) {
		topicLoads++
		return TopicSimpleVoPage{}, nil
	})
	if categories.Load() != before || topicLoads != 1 {
		t.Fatalf("unexpected category refresh or topic loads=%d", topicLoads)
	}
}

func TestSiteStatsReadsTopicPostMaxIds(t *testing.T) {
	conn := dbconnect.Connect()
	if err := conn.AutoMigrate(&topics.Entity{}, &posts.Entity{}, &users.EntityComplete{}, &dailyStats.Entity{}, &pageConfig.Entity{}); err != nil {
		t.Fatalf("migrate site stats tables: %v", err)
	}
	conn.Unscoped().Delete(&topics.Entity{}, 990010)
	conn.Unscoped().Delete(&posts.Entity{}, 990020)
	conn.Unscoped().Delete(&users.EntityComplete{}, 990001)

	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	conn.Create(&users.EntityComplete{Id: 990001, Username: "stat-user"})
	conn.Create(&topics.Entity{Id: 990010, Title: "stats topic", UserId: 990001, Status: 1, CreatedAt: now, UpdatedAt: now})
	conn.Create(&posts.Entity{Id: 990020, TopicId: 990010, PostNo: 1, UserId: 990001, CreatedAt: now, UpdatedAt: now})

	deleted := posts.Entity{Id: 990021, TopicId: 990010, PostNo: 2, UserId: 990001}
	conn.Unscoped().Delete(&deleted)
	if err := conn.Create(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := conn.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Unscoped().Delete(&deleted) })
	for key, delta := range map[dailyStats.StatType]int64{dailyStats.StatTypeRegCount: 2, dailyStats.StatTypeTopicCount: 7} {
		for _, day := range []time.Time{now, now.AddDate(0, -1, 0)} {
			if err := dailyStats.Increment(day, key, delta); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				conn.Where("stat_date = ? AND stat_key = ?", day.Format("2006-01-02"), key).Delete(&dailyStats.Entity{})
			})
		}
	}
	row, err := dailyStats.SiteTotals(t.Context(), now)
	if err != nil || row.UserMonthCount != 2 || row.TopicMonthCount != 7 {
		t.Fatalf("monthly totals: %+v, err=%v", row, err)
	}
	if n, _ := measureReads(t, "refresh statistics", func() {
		if err := siteStats.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
	}); n != 1 {
		t.Fatalf("refresh used %d queries", n)
	}
	before := siteStats.Load()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := siteStats.Refresh(ctx); err == nil || before != siteStats.Load() {
		t.Fatal("failed refresh replaced statistics")
	}
	currentPageConfigs()
	nextStatsRefresh.Store(0)
	if n, _ := measureReads(t, "due statistics", func() {
		for range 10 {
			GetSiteStatisticsData()
		}
	}); n != 1 {
		t.Fatalf("due statistics used %d reads", n)
	}
	stats := GetSiteStatisticsData()
	if n, _ := measureReads(t, "cached statistics", func() { stats = GetSiteStatisticsData() }); n != 0 {
		t.Fatalf("stats used %d reads", n)
	}
	if stats.UserCount != 990001 || stats.TopicMaxID != 990010 || stats.PostMaxID != 990020 {
		t.Fatalf("unexpected site statistics: %+v", stats)
	}
}

func TestSparseAudienceHint(t *testing.T) {
	categories := map[uint64]*category.Entity{
		1: {TopicCount: 250}, 2: {TopicCount: 6}, 3: {TopicCount: 1}, 4: {}, 5: {TopicCount: ^uint64(0)},
	}
	if sparseAudience(map[uint64]*category.Entity{1: categories[1]}, []uint64{1}) {
		t.Fatal("all categories readable")
	}
	for _, tc := range []struct {
		readable []uint64
		want     bool
	}{
		{[]uint64{1, 2}, true}, {[]uint64{1, 2, 3}, false}, {[]uint64{1, 99}, false},
		{[]uint64{4}, false}, {[]uint64{1, 5}, false},
	} {
		if got := sparseAudience(categories, tc.readable); got != tc.want {
			t.Errorf("readable %v: got %v, want %v", tc.readable, got, tc.want)
		}
	}
}

func TestRefreshScopeIncludesReadableCategories(t *testing.T) {
	ClearTopicListRows()
	t.Cleanup(ClearTopicListRows)
	for _, id := range []uint64{42, 17, 42} {
		q := TopicListQuery{Page: 1, Audience: "guest", Readable: []uint64{id}}
		page, err := topicSimpleVoCache.GetOrLoad(t.Context(), q.key(), func(context.Context) (TopicSimpleVoPage, error) {
			return TopicSimpleVoPage{HasNext: q.Readable[0] == 42}, nil
		})
		if err != nil || page.HasNext != (id == 42) {
			t.Fatalf("category %d reused another audience: %v %v", id, page, err)
		}
	}
}
