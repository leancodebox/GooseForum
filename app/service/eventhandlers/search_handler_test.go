package eventhandlers

import (
	"context"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
	"testing"
)

func TestDisabledSearchDoesNotLoadTopic(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&topics.Entity{}, &posts.Entity{}); err != nil {
		t.Fatal(err)
	}
	topic := topics.Entity{Title: "index", FirstPostId: 1}
	if err := db.Create(&topic).Error; err != nil {
		t.Fatal(err)
	}
	defer db.Delete(&topic)
	n := 0
	const key = "test:disabled-search"
	if err := db.Callback().Query().Before("gorm:query").Register(key, func(*gorm.DB) { n++ }); err != nil {
		t.Fatal(err)
	}
	defer db.Callback().Query().Remove(key)
	ctx := context.Background()
	for _, err := range []error{
		handleTopicUpdated(ctx, &TopicUpdatedEvent{Topic: &topic}),
		handleTopicPublished(ctx, &TopicPublishedEvent{Topic: &topic}),
		handlePostUpdated(ctx, &PostUpdatedEvent{TopicID: topic.Id}),
		handleCommentSearch(ctx, &CommentCreatedEvent{TopicId: topic.Id}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n != 0 {
		t.Fatalf("disabled search issued %d queries", n)
	}
}
