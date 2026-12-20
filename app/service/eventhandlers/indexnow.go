package eventhandlers

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/indexnow"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
)

type IndexNowRequestedEvent struct{ TopicID uint64 }

func requestIndexNow(topic *topics.Entity) {
	if topic.IsPublished() && hotdataserve.GetSEOConfigCache().IndexNow.Enabled {
		eventbus.Publish(context.Background(), &IndexNowRequestedEvent{TopicID: topic.Id})
	}
}

func handleIndexNowRequested(_ context.Context, event *IndexNowRequestedEvent) error {
	if event == nil || event.TopicID == 0 || !hotdataserve.GetSEOConfigCache().IndexNow.Enabled {
		return nil
	}
	topic := topics.GetInteractionTarget(event.TopicID)
	if topic.Id == 0 || !topic.IsPublished() {
		return nil
	}
	if guest, err := accesscontrol.Resolve(0); err == nil && guest.CanReadCategory(topic.MainCategoryId) {
		indexnow.Notify(urlconfig.PostDetail(event.TopicID))
	}
	return nil
}
