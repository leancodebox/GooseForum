package hotdataserve

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
)

// Shared across all viewers. Concurrent misses can share the same query.
var publicTopicMaxCache = sharedcache.NewRefreshing[uint64]("public-topic-max", 1, time.Minute)

func init() {
	clientbroadcast.RegisterInvalidator(clientbroadcast.SiteKind, func(uint64) {
		ClearPublicTopicMaxCache()
		seoXMLCache.Clear(context.Background())
	})
}

func PublicTopicMaxID(ctx context.Context) (uint64, error) {
	return publicTopicMaxCache.GetOrLoad(ctx, "max", topics.PublicMaxID)
}

func ClearPublicTopicMaxCache() {
	// sharedcache logs invalidation failures; always detach any in-flight load.
	_ = publicTopicMaxCache.Clear(context.Background())
}
