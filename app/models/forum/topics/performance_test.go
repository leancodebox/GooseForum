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
	// Hide the last topic from this viewer, then unlink it. Both plans must
	// produce the same pages, including the final partial page.
	for _, sort := range []string{"latest", "new", "popular", "hot"} {
		for _, page := range []int{1, 2, 7, 8} {
			q := PageQuery{Page: page, PageSize: 20, Sort: sort, FilterStatus: true, FilterAudience: true, ReadableCategoryIds: []uint64{1}}
			want, err := PageWithDB(db, q)
			if err != nil {
				t.Fatal(err)
			}
			q.CategoryId = 99
			for _, effective := range []int{1, 0} {
				if err := db.Model(&links[256]).Update("effective", effective).Error; err != nil {
					t.Fatal(err)
				}
				got, err := PageWithDB(db, q)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("sort %s page %d effective %d: %v, got %d want %d", sort, page, effective, err, len(got.Data), len(want.Data))
				}
			}
		}
	}
}
