package eventhandlers

import (
	"context"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topicwrite"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/contentmoderationservice"
	"github.com/leancodebox/GooseForum/app/service/fileusageservice"
	"github.com/leancodebox/GooseForum/app/service/mentionservice"
	"github.com/leancodebox/GooseForum/app/service/oneboxservice"
	"github.com/leancodebox/GooseForum/app/service/postservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

// ContentReviewRequestedEvent requests automatic review of one persisted
// content version. A newer edit or manual decision invalidates the event.
type ContentReviewRequestedEvent struct {
	Topic       bool
	ID          uint64
	Version     uint64
	KeepExcerpt bool
}

// ShouldPublishVisiblePost reports whether a post transition is handled by
// PublishVisiblePost.
func ShouldPublishVisiblePost(topic topics.Entity, post posts.Entity, wasPublished bool) bool {
	return topic.IsPublished() && post.ProcessStatus == 0 && !wasPublished
}

func handleContentReviewRequested(ctx context.Context, event *ContentReviewRequestedEvent) error {
	if event == nil || event.ID == 0 {
		return nil
	}
	if event.Topic {
		return reviewTopicContent(ctx, event)
	}
	return reviewPostContent(ctx, event)
}

func reviewTopicContent(ctx context.Context, event *ContentReviewRequestedEvent) error {
	topic := topics.Get(event.ID)
	if topic.Id == 0 || topic.ModerationVersion != event.Version || topic.ModerationStatus != "pending" {
		return nil
	}
	post := posts.Get(topic.FirstPostId)
	if post.Id == 0 {
		return nil
	}
	firstPublication := topic.PublishedAt == nil
	wasCounted := topic.IsPublished()
	// Pending is assigned only after an explicit publication request.
	topic.Status = 1
	originalContent := post.Content
	text, err := contentmoderationservice.ReviewTopicText(ctx, &topic, &post)
	if err != nil {
		return err
	}
	if err := topicwrite.SaveTopicAndFirstPost(topicwrite.FirstPostWrite{
		Topic: &topic, FirstPost: &post, CategoryIDs: topic.CategoryIds,
		ExpectedVersion: &event.Version, ReviewOnly: true,
	}); err != nil {
		return err
	}
	fileusageservice.ReplaceTopic(topic.Id, topic.UserId, post.Content, post.SourceVersion)
	hotdataserve.ClearTopicWriteCaches(wasCounted != topic.IsPublished())
	PublishTopicReviewResult(&topic, &post, firstPublication, event.KeepExcerpt && post.Content == originalContent, &text)
	return nil
}

func reviewPostContent(ctx context.Context, event *ContentReviewRequestedEvent) error {
	post := posts.Get(event.ID)
	if post.Id == 0 || post.ModerationVersion != event.Version || post.ModerationStatus != "pending" {
		return nil
	}
	topic := topics.Get(post.TopicId)
	if topic.Id == 0 {
		return nil
	}
	wasVisible, wasPublished := post.ProcessStatus == 0, post.WasPublished()
	if err := contentmoderationservice.ReviewPost(ctx, &post); err != nil {
		return err
	}
	if err := posts.SaveReviewed(&post, event.Version); err != nil {
		return err
	}
	if wasVisible != (post.ProcessStatus == 0) {
		postservice.SyncTopicPostStats(topic, post, post.ProcessStatus != 0)
	}
	fileusageservice.ReplacePost(post.Id, post.UserId, post.Content, post.SourceVersion)
	if ShouldPublishVisiblePost(topic, post, wasPublished) {
		PublishVisiblePost(topic, post)
	} else {
		hotdataserve.ClearTopicListCache()
		PublishPostUpdate(topic, post)
	}
	return nil
}

func PublishPostUpdate(topic topics.Entity, post posts.Entity) {
	oneboxservice.Enqueue(&post)
	mentionservice.Notify(topic, post)
	eventbus.Publish(context.Background(), &PostUpdatedEvent{TopicID: topic.Id})
}

// PublishTopicReviewResult dispatches the domain event produced by a topic
// write or review result.
func PublishTopicReviewResult(topic *topics.Entity, post *posts.Entity, firstPublication, keepExcerpt bool, text *string) {
	requestIndexNow(topic)
	if topic.IsPublished() {
		oneboxservice.Enqueue(post)
	}
	if !keepExcerpt {
		requestTopicSummary(topic, post, text)
	}
	mentionservice.Notify(*topic, *post)
	userservice.InvalidateUserPublicProfileCache(topic.UserId)
	if firstPublication && topic.IsPublished() {
		userStatistics.WriteTopic(topic.UserId)
		if maxID, err := topics.PublicMaxID(context.Background()); err != nil {
			slog.Warn("read public maximum after topic publication", "err", err)
		} else if maxID == topic.Id {
			clientbroadcast.Record(clientbroadcast.Site(), clientbroadcast.PublicTopics)
		}
		eventbus.Publish(context.Background(), &TopicPublishedEvent{Topic: topic, FirstPost: post})
		return
	}
	eventbus.Publish(context.Background(), &TopicUpdatedEvent{Topic: topic, FirstPost: post})
}

// PublishVisiblePost dispatches the domain event produced when a reply first
// becomes publicly visible.
func PublishVisiblePost(topic topics.Entity, post posts.Entity, knownParentUserID ...uint64) {
	if !topic.IsPublished() || post.ProcessStatus != 0 {
		return
	}
	userStatistics.WriteComment(post.UserId)
	oneboxservice.Enqueue(&post)
	userservice.InvalidateUserPublicProfileCache(post.UserId)
	// Reply counts and ranking refresh with the short-lived list. A reply
	// does not change topic visibility or the latest public topic ID.
	var parentUserID uint64
	if len(knownParentUserID) > 0 {
		parentUserID = knownParentUserID[0]
	} else if post.ReplyToPostId != 0 {
		parentUserID = posts.Get(post.ReplyToPostId).UserId
	}
	eventbus.Publish(context.Background(), &CommentCreatedEvent{
		TopicId: topic.Id, PostId: post.Id, PostNo: post.PostNo, UserId: post.UserId,
		Content: post.Content, TopicAuthorId: topic.UserId, ReplyToPostId: post.ReplyToPostId, ReplyToPostAuthorId: parentUserID,
	})
}
