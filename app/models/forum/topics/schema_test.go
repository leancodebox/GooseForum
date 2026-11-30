package topics_test

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
)

func TestTopicAndPostSchemaMigrates(t *testing.T) {
	conn, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	if err := conn.AutoMigrate(&topics.Entity{}, &posts.Entity{}); err != nil {
		t.Fatalf("migrate topic/post schema: %v", err)
	}

	if !conn.Migrator().HasTable("topics") {
		t.Fatal("topics table was not created")
	}
	if !conn.Migrator().HasTable("posts") {
		t.Fatal("posts table was not created")
	}

	for _, column := range []string{"title", "category_id", "main_category_id", "first_post_id", "last_post_id", "post_count", "reply_count", "excerpt"} {
		if !conn.Migrator().HasColumn(&topics.Entity{}, column) {
			t.Fatalf("topics.%s column was not created", column)
		}
	}

	for _, column := range []string{"topic_id", "post_no", "user_id", "content", "reply_to_post_id", "process_status"} {
		if !conn.Migrator().HasColumn(&posts.Entity{}, column) {
			t.Fatalf("posts.%s column was not created", column)
		}
	}

	if !conn.Migrator().HasIndex(&posts.Entity{}, "idx_posts_topic_no") {
		t.Fatal("posts idx_posts_topic_no index was not created")
	}
	if !conn.Migrator().HasIndex(&posts.Entity{}, "idx_posts_topic_created") {
		t.Fatal("posts idx_posts_topic_created index was not created")
	}
	for _, index := range []string{
		"idx_topics_main_category",
		"idx_topics_user_created",
		"idx_topics_list_default",
		"idx_topics_list_rank",
		"idx_topics_list_popular",
		"idx_topics_list_new",
	} {
		if !conn.Migrator().HasIndex(&topics.Entity{}, index) {
			t.Fatalf("topics %s index was not created", index)
		}
	}
}
