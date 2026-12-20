package eventhandlers

import (
	"context"

	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/indexnow"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
)

func handleIndexNowPublished(_ context.Context, event *TopicPublishedEvent) error {
	if event != nil && event.Topic != nil {
		notifyIndexNow(event.Topic.Id)
	}
	return nil
}
func handleIndexNowUpdated(_ context.Context, event *TopicUpdatedEvent) error {
	if event != nil && event.Topic != nil {
		notifyIndexNow(event.Topic.Id)
	}
	return nil
}
func notifyIndexNow(id uint64) {
	if !hotdataserve.GetSEOConfigCache().IndexNow.Enabled {
		return
	}
	if topicPubliclyReadable(topics.GetSimple(id)) {
		indexnow.Notify(urlconfig.PostDetail(id))
	}
}
