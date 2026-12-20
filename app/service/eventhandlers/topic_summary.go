package eventhandlers

import (
	"context"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/aiservice"
	"github.com/leancodebox/GooseForum/app/service/contentmoderationservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

type TopicSummaryRequestedEvent struct {
	Source   topics.ExcerptSource
	AuthorID uint64
	Revision uint64
}

func requestTopicSummary(topic *topics.Entity, post *posts.Entity) {
	if !topic.IsPublished() || (topic.ModerationStatus != "none" && topic.ModerationStatus != "approved") || post.ProcessStatus != 0 {
		return
	}
	if revision := aiservice.SummaryRevision(); revision != 0 {
		eventbus.Publish(context.Background(), &TopicSummaryRequestedEvent{
			AuthorID: topic.UserId,
			Revision: revision,
			Source: topics.ExcerptSource{
				TopicID: topic.Id, TopicVersion: topic.ModerationVersion,
				PostID: post.Id, PostVersion: post.ModerationVersion, CategoryID: topic.MainCategoryId,
			},
		})
	}
}

func handleTopicSummaryRequested(ctx context.Context, event *TopicSummaryRequestedEvent) error {
	if event == nil || event.Revision == 0 || event.Revision != aiservice.SummaryRevision() {
		return nil
	}
	source := event.Source
	guest, err := accesscontrol.Resolve(0)
	if err != nil || !guest.CanReadCategory(source.CategoryID) {
		return nil
	}
	body, err := posts.GetExcerptBody(ctx, source)
	if err != nil || body.Content == "" {
		return err
	}
	value, err := aiservice.Summarize(ctx, event.Revision, body.Content, body.SourceVersion)
	if err != nil {
		// Keep the local excerpt. Do not retry a paid request via the event bus.
		slog.Warn("topic summary unavailable", "topic", source.TopicID, "err", err)
		return nil
	}
	if value == "" || event.Revision != aiservice.SummaryRevision() {
		return nil
	}
	value, err = contentmoderationservice.ReviewExcerpt(ctx, value)
	if err != nil {
		slog.Warn("topic summary review unavailable", "topic", source.TopicID, "err", err)
		return nil
	}
	if value == "" || event.Revision != aiservice.SummaryRevision() {
		return nil
	}
	updated, err := posts.UpdateTopicExcerpt(ctx, source, value)
	if err != nil {
		slog.Warn("topic summary write failed", "topic", source.TopicID, "err", err)
		return nil
	}
	if updated {
		hotdataserve.ClearTopicListCache()
		userservice.InvalidateUserPublicProfileCache(event.AuthorID)
	}
	return nil
}
