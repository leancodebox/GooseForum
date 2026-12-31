package forum

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topicCategoryIndex"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/userBadges"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func BenchmarkForumPages(b *testing.B) {
	gin.SetMode(gin.TestMode)
	const cid = 997300
	ensureForumTestAccessCategory(b, cid)
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&posts.Entity{}, &users.EntityComplete{}, &pageConfig.Entity{}, &topicCategoryIndex.Entity{}, &userBadges.Entity{}); err != nil {
		b.Fatal(err)
	}
	authors := make([]users.EntityComplete, 20)
	for i := range authors {
		authors[i].Username = fmt.Sprintf("benchreader%d", i)
	}
	if err := db.Create(&authors).Error; err != nil {
		b.Fatal(err)
	}
	var ids []uint64
	b.Cleanup(func() {
		db.Unscoped().Where("topic_id IN ?", ids).Delete(&posts.Entity{})
		db.Unscoped().Where("id IN ?", ids).Delete(&topics.Entity{})
		db.Unscoped().Delete(&authors)
		hotdataserve.ClearTopicWriteCaches(true)
	})
	for i := range 25 {
		topic := topics.Entity{Title: fmt.Sprintf("Benchmark discussion %d", i), Excerpt: "Discussing forum features", CategoryIds: []uint64{cid}, MainCategoryId: cid, UserId: authors[i%len(authors)].Id, Status: 1, PostSeq: 20, ReplyCount: 19}
		if err := db.Create(&topic).Error; err != nil {
			b.Fatal(err)
		}
		ids = append(ids, topic.Id)
		rows := make([]posts.Entity, 20)
		for j := range rows {
			content := fmt.Sprintf("Forum post %d. %s", j, strings.Repeat("这是一个普通论坛帖子。 Discussion of forum features. ", 5))
			rows[j] = posts.Entity{TopicId: topic.Id, PostNo: uint64(j + 1), UserId: authors[(i+j)%len(authors)].Id, Content: content, RenderedHTML: "<p>" + content + "</p>\n", RenderedVersion: markdown2html.GetPostVersion()}
		}
		if err := db.Create(&rows).Error; err != nil {
			b.Fatal(err)
		}
		if err := db.Model(&topic).Updates(map[string]any{"first_post_id": rows[0].Id, "last_post_id": rows[19].Id}).Error; err != nil {
			b.Fatal(err)
		}
	}
	hotdataserve.ClearTopicWriteCaches(true)
	r := gin.New()
	r.GET("/", Home)
	r.GET("/p/post/:id", TopicDetail)
	for _, tc := range []struct{ name, path string }{
		{"home", "/"}, {"homeMiss", "/"}, {"topic", fmt.Sprintf("/p/post/%d", ids[24])},
	} {
		for _, jsonPage := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/json=%t", tc.name, jsonPage), func(b *testing.B) {
				run := func() *httptest.ResponseRecorder {
					if tc.name == "homeMiss" {
						hotdataserve.ClearTopicListRows()
					}
					req := httptest.NewRequest("GET", tc.path, nil)
					if jsonPage {
						req.Header.Set("X-Goose-Page", "true")
					}
					w := httptest.NewRecorder()
					r.ServeHTTP(w, req)
					return w
				}
				w := run()
				if w.Code != 200 || !strings.Contains(w.Body.String(), "Benchmark discussion 24") {
					b.Fatalf("status %d: %.300s", w.Code, w.Body.String())
				}
				reads, _ := measureReads(b, tc.name, func() { run() })
				for b.Loop() {
					if w := run(); w.Code != 200 {
						b.Fatal(w.Code)
					}
				}
				b.ReportMetric(float64(reads), "SELECTs/op")
				b.ReportMetric(float64(w.Body.Len()), "response-B/op")
			})
		}
	}
}

func BenchmarkCategoryMiss(b *testing.B) {
	gin.SetMode(gin.TestMode)
	const cid = 997301
	ensureForumTestAccessCategory(b, cid)
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&users.EntityComplete{}, &pageConfig.Entity{}, &topicCategoryIndex.Entity{}, &userBadges.Entity{}); err != nil {
		b.Fatal(err)
	}
	author := users.EntityComplete{Username: "categoryreader"}
	if err := db.Create(&author).Error; err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		db.Unscoped().Delete(&author)
		hotdataserve.ClearTopicCategoryCache()
	})
	r := gin.New()
	r.GET("/c/:id", Category)
	for _, size := range []int{10, 256} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			rows := make([]topics.Entity, size)
			for i := range rows {
				rows[i] = topics.Entity{Title: fmt.Sprintf("Category sample %d", i), CategoryIds: []uint64{cid}, MainCategoryId: cid, UserId: author.Id, Status: 1}
			}
			if err := db.Create(&rows).Error; err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { db.Unscoped().Delete(&rows) })
			links := make([]topicCategoryIndex.Entity, size)
			for i, row := range rows {
				links[i] = topicCategoryIndex.Entity{TopicId: row.Id, CategoryId: cid, Effective: 1}
			}
			if err := db.Create(&links).Error; err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { db.Delete(&links) })
			hotdataserve.ClearTopicCategoryCache()
			req := httptest.NewRequest("GET", "/c/997301", nil)
			req.Header.Set("X-Goose-Page", "true")
			run := func() *httptest.ResponseRecorder {
				hotdataserve.ClearTopicListRows()
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				if w.Code != 200 {
					b.Fatal(w.Code)
				}
				return w
			}
			w := run()
			if !strings.Contains(w.Body.String(), fmt.Sprintf("Category sample %d", size-1)) {
				b.Fatal("missing topic")
			}
			reads, _ := measureReads(b, "category", func() { run() })
			for b.Loop() {
				run()
			}
			b.ReportMetric(float64(reads), "SELECTs/op")
			b.ReportMetric(float64(w.Body.Len()), "response-B/op")
		})
	}
}
