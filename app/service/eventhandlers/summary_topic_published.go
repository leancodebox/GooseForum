package eventhandlers

import (
	"context"
	"log/slog"
	"strings"

	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/service/summaryservice"
	"github.com/leancodebox/GooseForum/app/service/topicservice"
)

func handleSummaryTopicPublished(ctx context.Context, event *TopicPublishedEvent) error {
	if event == nil || event.Topic == nil {
		return nil
	}

	cfg := summary.LoadConfig()
	if !cfg.Enabled {
		return nil
	}
	if cfg.APIKey == "" {
		slog.Warn("summary skipped: api key not configured", "topic_id", event.Topic.Id)
		return nil
	}

	topic := topics.Get(event.Topic.Id)
	if topic.Id == 0 {
		return nil
	}

	firstPost := posts.Get(topic.FirstPostId)
	if firstPost.Id == 0 {
		return nil
	}

	// 已有摘要，不重复生成
	if strings.TrimSpace(firstPost.Summary) != "" {
		slog.Debug("summary skipped: already exists", "post_id", firstPost.Id)
		return nil
	}

	content := firstPost.Content
	if strings.TrimSpace(content) == "" {
		return nil
	}
	if len([]rune(content)) < cfg.MinLength {
		return nil
	}

	go func(postID uint64, content string) {
		text, err := summary.Generate(content, cfg)
		if err != nil {
			slog.Error("summary generate failed", "post_id", postID, "err", err)
			return
		}
		if text == "" {
			return
		}
		if err := topicservice.UpdateSummary(postID, text); err != nil {
			slog.Error("summary save failed", "post_id", postID, "err", err)
			return
		}
		slog.Info("summary saved", "post_id", postID, "summary", text)
	}(firstPost.Id, content)

	return nil
}