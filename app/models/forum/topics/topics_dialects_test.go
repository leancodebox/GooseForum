package topics

import (
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestListAcrossDialects(t *testing.T) {
	for _, driver := range []struct {
		name, env string
		open      func(string) gorm.Dialector
	}{
		{"sqlite", "", sqlite.Open},
		{"mysql", "GOOSEFORUM_MYSQL_TEST_DSN", mysql.Open},
		{"postgres", "GOOSEFORUM_POSTGRES_TEST_DSN", postgres.Open},
	} {
		t.Run(driver.name, func(t *testing.T) {
			dsn := ":memory:"
			if driver.env != "" {
				dsn = os.Getenv(driver.env)
				if dsn == "" {
					t.Skipf("%s is not set", driver.env)
				}
			}
			db, err := gorm.Open(driver.open(dsn), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			if err := db.AutoMigrate(&Entity{}, &topicCategoryIndex.Entity{}); err != nil {
				t.Fatal(err)
			}
			tx := db.Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			defer tx.Rollback()
			testListPlans(t, tx)
			if driver.name == "mysql" {
				testMySQLRecentCategory(t, tx)
			}
		})
	}
}

func testListPlans(t *testing.T, db *gorm.DB) {
	t.Helper()
	// Explicit topic IDs advance MySQL AUTO_INCREMENT even on rollback.
	// Keep timestamps in category IDs only.
	var base uint64
	if err := db.Raw("SELECT COALESCE(MAX(id), 0) + 1 FROM topics").Row().Scan(&base); err != nil {
		t.Fatal(err)
	}
	categoryBase := uint64(time.Now().UnixMicro())
	// Every readable row belongs to the test category. The remaining rows
	// exercise visibility, moderation, soft deletes and inactive links.
	rows := make([]Entity, 257)
	links := make([]topicCategoryIndex.Entity, 257)
	for i := range rows {
		id := base + uint64(i)
		rows[i] = Entity{Id: id, MainCategoryId: categoryBase + uint64(i%2), Status: 1, ViewCount: uint64(i % 11), PinWeight: i % 3, Title: "test"}
		links[i] = topicCategoryIndex.Entity{TopicId: id, CategoryId: categoryBase + 2, Effective: 1}
	}
	rows[0].ProcessStatus = 1
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(db.Create(&rows).Error)
	must(db.Create(&links).Error)
	must(db.Delete(&rows[2]).Error)
	for _, stage := range []string{"recent", "old", "small"} {
		switch stage {
		case "old":
			must(db.Create(&Entity{Id: base + 100000, MainCategoryId: categoryBase + 1, Status: 1}).Error)
		case "small":
			// Unlink a topic that this reader cannot see.
			must(db.Model(&links[1]).Update("effective", 0).Error)
		}
		for _, order := range []string{"latest", "new", "popular", "hot"} {
			for _, page := range []int{1, 2, 13, 14} {
				q := PageQuery{Page: page, PageSize: 10, FilterAudience: true, ReadableCategoryIds: []uint64{categoryBase}, FilterStatus: true, Sort: order}
				want, err := PageWithDB(db, q)
				must(err)
				q.CategoryId = categoryBase + 2
				got, err := PageWithDB(db, q)
				must(err)
				if !reflect.DeepEqual(got, want) || page == 1 && len(got.Data) != 10 {
					t.Fatalf("%s %s page %d: got %d rows, want %d", stage, order, page, len(got.Data), len(want.Data))
				}
			}
		}
	}

	// The inactive link must also be excluded for a reader who can see
	// its topic. With all other odd offsets active there are 127 matches.
	inactive := PageQuery{CategoryId: categoryBase + 2, Page: 13, PageSize: 10,
		FilterStatus: true, FilterAudience: true, ReadableCategoryIds: []uint64{categoryBase + 1}}
	last, err := PageWithDB(db, inactive)
	must(err)
	if len(last.Data) != 7 || last.HasNext {
		t.Fatalf("unexpected final page with inactive link: %d rows, next %v", len(last.Data), last.HasNext)
	}

	// A selective MySQL query must retain the optimizer's choice of join
	// order even when a category filter is present.
	if db.Dialector.Name() == "mysql" {
		for _, q := range []PageQuery{
			{CategoryId: categoryBase + 2, FilterStatus: true, Search: "test"},
			{CategoryId: categoryBase + 2, FilterStatus: true, FilterAudience: true, SparseAudience: true, ReadableCategoryIds: []uint64{categoryBase}},
		} {
			plan, err := planTopicPage(db, q)
			must(err)
			if plan.category != automaticJoin {
				t.Fatalf("unexpected selective query plan: %+v", plan)
			}
		}
	}

	if db.Dialector.Name() == "postgres" {
		// Force the lateral plan with 4097 old memberships, including
		// unreadable rows, below a full sample of unrelated pinned topics.
		more := make([]Entity, 3841+1050)
		members := make([]topicCategoryIndex.Entity, 3841)
		for i := range more {
			id := base + 10000 + uint64(i)
			more[i] = Entity{Id: id, Status: 1, MainCategoryId: categoryBase + 1}
			if i < len(members) {
				members[i] = topicCategoryIndex.Entity{TopicId: id, CategoryId: categoryBase + 2, Effective: 1}
			} else {
				more[i].PinWeight = 10
			}
		}
		must(db.CreateInBatches(more, 100).Error)
		must(db.CreateInBatches(members, 100).Error)
		plan, err := topicCategoryPlan(db, categoryBase+2, "latest")
		must(err)
		if plan != categoryIDs {
			t.Fatalf("expected old category plan, got %d", plan)
		}
		q := PageQuery{Page: 1, PageSize: 20, FilterStatus: true, FilterAudience: true, ReadableCategoryIds: []uint64{categoryBase}}
		want, err := PageWithDB(db, q)
		must(err)
		q.CategoryId = categoryBase + 2
		got, err := PageWithDB(db, q)
		must(err)
		if !reflect.DeepEqual(got, want) {
			t.Fatal("old category page differs from visible rows")
		}
	}

	// Use the same ordering with two page sizes to cross the late lookup
	// threshold while keeping the first requested row identical.
	extra := make([]Entity, 350)
	for i := range extra {
		extra[i] = Entity{Id: base + 1000 + uint64(i), MainCategoryId: categoryBase, Status: 1}
	}
	must(db.CreateInBatches(extra, 100).Error)
	q := PageQuery{Page: 17, PageSize: 20, FilterStatus: true, FilterAudience: true, ReadableCategoryIds: []uint64{categoryBase}}
	wide, err := PageWithDB(db, q)
	must(err)
	q.Page, q.PageSize = 33, 10
	deep, err := PageWithDB(db, q)
	must(err)
	if len(wide.Data) != 20 || !deep.HasNext || !reflect.DeepEqual(deep.Data, wide.Data[:10]) {
		t.Fatalf("deep page drift: got %d rows, next %v", len(deep.Data), deep.HasNext)
	}
}

func testMySQLRecentCategory(t *testing.T, db *gorm.DB) {
	t.Helper()
	var base uint64
	if err := db.Raw("SELECT COALESCE(MAX(id), 0) + 1 FROM topics").Row().Scan(&base); err != nil {
		t.Fatal(err)
	}
	categoryID := uint64(time.Now().UnixMicro())
	rows := make([]Entity, 4097)
	links := make([]topicCategoryIndex.Entity, len(rows))
	for i := range rows {
		id := base + uint64(i)
		rows[i] = Entity{Id: id, Status: 1, MainCategoryId: categoryID}
		links[i] = topicCategoryIndex.Entity{TopicId: id, CategoryId: categoryID, Effective: 1}
	}
	if err := db.CreateInBatches(rows, 100).Error; err != nil {
		t.Fatal(err)
	}
	q := PageQuery{CategoryId: categoryID, FilterStatus: true, PageSize: 20, Sort: "latest"}
	start := 0
	for _, size := range []int{300, 4096, 4097} {
		if err := db.CreateInBatches(links[start:size], 100).Error; err != nil {
			t.Fatal(err)
		}
		start = size
		want := automaticJoin
		if size > 4096 {
			want = globalOrder
		}
		plan, err := planTopicPage(db, q)
		if err != nil || plan.category != want {
			t.Fatalf("%d recent memberships: got plan %d, want %d: %v", size, plan.category, want, err)
		}
		if size == 300 {
			// Page 15 needs a 301st match to report a next page.
			for _, page := range []int{14, 15, 16} {
				query := q
				query.Page = page
				got, err := PageWithDB(db, query)
				if err != nil || len(got.Data) != min(20, (16-page)*20) || got.HasNext != (page < 15) {
					t.Fatalf("page %d: %d rows, next %v: %v", page, len(got.Data), got.HasNext, err)
				}
			}
		}
	}
}
