package eventhandlers

import (
	"context"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/indexnowservice"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
)

// handleIndexNowTopicPublished 在主题发布事件发生时异步推送 IndexNow。
func handleIndexNowTopicPublished(ctx context.Context, event *TopicPublishedEvent) error {
	if event == nil || event.Topic == nil {
		return nil
	}

	topic := topics.Get(event.Topic.Id)
	if topic.Id == 0 {
		return nil
	}

	siteURL := hotdataserve.GetSiteSettingsConfigCache().SiteUrl
	if siteURL == "" {
		siteURL = setting.URL("")
	}
	if siteURL == "" {
		slog.Warn("indexnow skipped: site url not configured", "topic_id", topic.Id)
		return nil
	}

	topicURL := siteURL + urlconfig.PostDetail(topic.Id)
	indexnowservice.NotifyTopic(siteURL, topicURL)
	return nil
}