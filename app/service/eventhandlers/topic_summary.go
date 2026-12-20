package eventhandlers

import (
	"context"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/topicsummaryservice"
)

type TopicSummaryRequestedEvent struct {
	Source   topics.ExcerptSource
	Text     string
	Revision topicsummaryservice.Version
}

func requestTopicSummary(topic *topics.Entity, post *posts.Entity, text *string) {
	if !topic.IsPublished() || (topic.ModerationStatus != "none" && topic.ModerationStatus != "approved") || post.ProcessStatus != 0 {
		return
	}
	if revision, input := topicsummaryservice.PrepareText(text); revision != (topicsummaryservice.Version{}) {
		eventbus.Publish(context.Background(), &TopicSummaryRequestedEvent{
			Text:     input,
			Revision: revision,
			Source: topics.ExcerptSource{
				TopicID: topic.Id, TopicVersion: topic.ModerationVersion,
				PostID: post.Id, PostVersion: post.ModerationVersion, CategoryID: topic.MainCategoryId,
			},
		})
	}
}

func handleTopicSummaryRequested(ctx context.Context, event *TopicSummaryRequestedEvent) error {
	if event == nil || event.Revision == (topicsummaryservice.Version{}) || event.Revision != topicsummaryservice.CurrentVersion() {
		return nil
	}
	source := event.Source
	guest, err := accesscontrol.Resolve(0)
	if err != nil || !guest.CanReadCategory(source.CategoryID) {
		return nil
	}
	var value string
	if event.Text != "" {
		if current, err := posts.ExcerptSourceCurrent(ctx, source); err != nil || !current {
			return err
		}
		value, err = topicsummaryservice.GenerateText(ctx, event.Revision, event.Text)
	} else {
		body, readErr := posts.GetExcerptBody(ctx, source)
		if readErr != nil || body.Content == "" {
			return readErr
		}
		value, err = topicsummaryservice.Generate(ctx, event.Revision, body.Content, body.SourceVersion)
	}
	if err != nil {
		// Keep the local excerpt. Do not retry a paid request via the event bus.
		slog.Warn("topic summary unavailable", "topic", source.TopicID, "err", err)
		return nil
	}
	if value == "" || event.Revision != topicsummaryservice.CurrentVersion() {
		return nil
	}
	updated, err := posts.UpdateTopicExcerpt(ctx, source, value)
	if err != nil {
		slog.Warn("topic summary write failed", "topic", source.TopicID, "err", err)
		return nil
	}
	if updated {
		hotdataserve.ClearTopicListRows()
	}
	return nil
}
