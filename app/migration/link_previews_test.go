package migration

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/http/controllers/markdown2html"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/service/oneboxservice"
	"gorm.io/gorm"
)

func TestMigrateLinkPreviews(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, _ := db.DB()
	defer conn.Close()
	if err := db.AutoMigrate(&posts.Entity{}); err != nil {
		t.Fatal(err)
	}
	domains := []string{"go.dev"}
	if err := migrateLinkPreviews(db, domains); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE onebox_cache (url_hash char(64) PRIMARY KEY,title text,description text,expires_at datetime)").Error; err != nil {
		t.Fatal(err)
	}
	body := markdown2html.PostMarkdownToHTML("https://go.dev/one\n\nhttps://go.dev/two")
	keys := oneboxservice.CandidateKeys(body, domains)
	for i, ttl := range []time.Duration{time.Hour, -time.Hour} {
		if err := db.Exec("INSERT INTO onebox_cache VALUES (?, ?, ?, ?)", keys[i], "Guide", "Content", time.Now().Add(ttl)).Error; err != nil {
			t.Fatal(err)
		}
	}
	post := posts.Entity{RenderedHTML: body, ModerationVersion: 4}
	if err := db.Create(&post).Error; err != nil {
		t.Fatal(err)
	}
	if err := migrateLinkPreviews(db, domains); err != nil {
		t.Fatal(err)
	}
	db.Exec("UPDATE onebox_cache SET title = 'new'")
	if err := migrateLinkPreviews(db, domains); err != nil {
		t.Fatal(err)
	}
	var got posts.Entity
	if err := db.First(&got, post.Id).Error; err != nil {
		t.Fatal(err)
	}
	if len(got.LinkPreviews) != 1 || got.LinkPreviews[0].Title != "Guide" || got.LinkPreviews[0].URLHash != keys[0] || !post.UpdatedAt.Equal(got.UpdatedAt) {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
}
