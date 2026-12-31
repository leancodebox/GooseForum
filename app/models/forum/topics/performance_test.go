package topics

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
)

func BenchmarkCategoryPage(b *testing.B) {
	conn := openCategoryBenchmarkDB(b, ":memory:")
	for id := 1; id <= 4096; id++ {
		if err := conn.Create(&Entity{Id: uint64(id), Status: 1, MainCategoryId: 1}).Error; err != nil {
			b.Fatal(err)
		}
	}
	for _, size := range []int{10, 256, 4096} {
		for id := 1; id <= size; id++ {
			if err := conn.Create(&topicCategoryIndex.Entity{TopicId: uint64(id), CategoryId: uint64(size), Effective: 1}).Error; err != nil {
				b.Fatal(err)
			}
		}
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			q := PageQuery{Page: 1, PageSize: 20, FilterStatus: true, FilterAudience: true, ReadableCategoryIds: []uint64{1}, CategoryId: uint64(size)}
			for b.Loop() {
				page, err := PageWithDB(conn, q)
				if err != nil || len(page.Data) != min(size, 20) || page.HasNext != (size > 20) {
					b.Fatal(err, len(page.Data))
				}
			}
		})
	}
}

func BenchmarkViewFlush(b *testing.B) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		b.Fatal(err)
	}
	rows := make([]Entity, 256)
	if err := db.Create(&rows).Error; err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { db.Unscoped().Delete(&rows) })
	for _, size := range []int{1, 256} {
		counts := make(map[uint64]uint64)
		for i, r := range rows[:size] {
			counts[r.Id] = 1 + uint64(i%4)
		}
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			for b.Loop() {
				if err := IncrementViews(counts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestViewFlushGroupsAndChunks(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&Entity{}); err != nil {
		t.Fatal(err)
	}
	rows := make([]Entity, 260)
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&rows) })
	counts := map[uint64]uint64{0: 7}
	ids := make([]uint64, len(rows))
	for i, row := range rows {
		ids[i] = row.Id
		counts[row.Id] = 3
	}
	counts[ids[0]] = 0
	counts[ids[1]] = 5
	for range 2 {
		if err := IncrementViews(counts); err != nil {
			t.Fatal(err)
		}
	}
	var got []Entity
	if err := db.Where("id IN ?", ids).Order("id").Find(&got).Error; err != nil || len(got) != len(rows) {
		t.Fatal(err, len(got))
	}
	for i, row := range got {
		if row.ViewCount != 2*counts[row.Id] || !row.UpdatedAt.Equal(rows[i].UpdatedAt) {
			t.Fatalf("unexpected update for topic %d: %d views, updated %v", row.Id, row.ViewCount, row.UpdatedAt)
		}
	}
}

func TestCategoryPlanBoundary(t *testing.T) {
	db := openCategoryBenchmarkDB(t, ":memory:")
	rows := make([]Entity, 257)
	links := make([]topicCategoryIndex.Entity, len(rows))
	for i := range rows {
		id := uint64(i + 1)
		rows[i] = Entity{Id: id, MainCategoryId: 1 + id%2, Status: 1, ViewCount: 258 - id, PinWeight: i % 3}
		links[i] = topicCategoryIndex.Entity{TopicId: id, CategoryId: 99, Effective: 1}
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&links).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&rows[1]).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&rows[3]).Update("process_status", 1).Error; err != nil {
		t.Fatal(err)
	}
	// Only the hidden last topic changes membership. All plans must match
	// the same audience-filtered pages, even with stale count hints.
	for _, tc := range []struct {
		name      string
		effective int
		plan      categoryPlan
	}{
		{"recent", 1, globalOrder}, {"small", 0, categoryRows}, {"old", 1, categoryIDs},
	} {
		if tc.name == "old" {
			if err := db.Create(&Entity{Id: 100000, MainCategoryId: 2, Status: 1}).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Model(&links[256]).Update("effective", tc.effective).Error; err != nil {
			t.Fatal(err)
		}
		if plan, err := sqliteCategoryPlan(db, 99, "latest"); err != nil || plan != tc.plan {
			t.Fatalf("%s plan = %d: %v", tc.name, plan, err)
		}
		for _, sort := range []string{"latest", "new", "popular", "hot"} {
			for _, page := range []int{1, 2, 7, 8} {
				q := PageQuery{Page: page, PageSize: 20, Sort: sort, FilterStatus: true, FilterAudience: true, ReadableCategoryIds: []uint64{1}}
				want, err := PageWithDB(db, q)
				if err != nil {
					t.Fatal(err)
				}
				for _, plan := range []struct {
					id   uint64
					hint bool
				}{{0, true}, {99, true}, {99, false}} {
					q.CategoryId, q.SparseAudience = plan.id, plan.hint
					got, err := PageWithDB(db, q)
					if err != nil || !reflect.DeepEqual(got, want) {
						t.Fatalf("%s sort %s page %d plan %+v: %v, got %d want %d", tc.name, sort, page, plan, err, len(got.Data), len(want.Data))
					}
				}
			}
		}
	}
}

func TestOldCategoryAndDeepPages(t *testing.T) {
	db := openCategoryBenchmarkDB(t, ":memory:")
	// More than the old 16K ceiling, with unrelated recent topics and
	// restricted, pending and deleted rows interleaved before pagination.
	for _, stmt := range []string{
		`WITH RECURSIVE seq(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM seq WHERE n<17000)
         INSERT INTO topics(id, status, main_category_id, process_status, pin_weight, deleted_at)
         SELECT n, 1, 1+n%2, n%7=0, n%3, CASE WHEN n%11=0 THEN '2026-01-01' END FROM seq`,
		"INSERT INTO topic_category_index(topic_id,category_id,effective) SELECT id,99,1 FROM topics",
		`WITH RECURSIVE extra(n) AS (VALUES(1000000) UNION ALL SELECT n+1 FROM extra WHERE n<1008191) INSERT INTO topics(id,status,main_category_id,pin_weight) SELECT n,1,2,3 FROM extra`,
		"UPDATE topics SET pin_weight=4 WHERE id<=3",
		"UPDATE topics SET view_count=10,rank_score=10 WHERE id<=100",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	if plan, err := sqliteCategoryPlan(db, 99, "latest"); err != nil || plan != categoryIDs {
		t.Fatalf("old category plan %v: %v", plan, err)
	}
	for _, sort := range []string{"hot", "popular"} {
		if plan, err := sqliteCategoryPlan(db, 99, sort); err != nil || plan != globalOrder {
			t.Fatalf("expected global order for %s, got %v: %v", sort, plan, err)
		}
	}
	var ids []uint64
	if err := db.Raw("SELECT id FROM topics WHERE main_category_id=1 AND status=1 AND process_status=0 AND deleted_at IS NULL ORDER BY pin_weight DESC,updated_at DESC,id DESC").Scan(&ids).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{0, 99} {
		for _, page := range []int{32, 33, len(ids)/20 + 1, len(ids)/20 + 2} {
			q := PageQuery{Page: page, PageSize: 20, FilterStatus: true, FilterAudience: true, ReadableCategoryIds: []uint64{1}, CategoryId: id, Sort: "latest"}
			got, err := PageWithDB(db, q)
			start := min((page-1)*20, len(ids))
			end := min(start+20, len(ids))
			if err != nil || got.HasNext != (end < len(ids)) || len(got.Data) != end-start {
				t.Fatalf("category %d page %d: %v, rows %d, next %v", id, page, err, len(got.Data), got.HasNext)
			}
			for i, row := range got.Data {
				if row.Id != ids[start+i] {
					t.Fatalf("category %d page %d row %d got %d want %d", id, page, i, row.Id, ids[start+i])
				}
			}
		}
	}
}
