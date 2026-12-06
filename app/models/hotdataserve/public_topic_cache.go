package hotdataserve

import (
	"context"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
)

// Shared across all viewers. Concurrent misses can share the same query.
var publicTopicMaxCache = sharedcache.NewFenced[uint64]("public-topic-max", 1)

var publicTopicLoads singleflight.Group

func init() {
	clientbroadcast.RegisterInvalidator(clientbroadcast.SiteKind, func(uint64) { ClearPublicTopicMaxCache() })
}

func PublicTopicMaxID() (uint64, error) {
	return loadPublicTopicMax(topics.PublicMaxID)
}
func ClearPublicTopicMaxCache() {
	// sharedcache logs invalidation failures; always detach any in-flight load.
	_ = publicTopicMaxCache.Clear(context.Background())
	publicTopicLoads.Forget("max")
}

func loadPublicTopicMax(load func() (uint64, error)) (uint64, error) {
	value, err, _ := publicTopicLoads.Do("max", func() (any, error) {
		return publicTopicMaxCache.GetOrLoad(context.Background(), "max", time.Minute, func(context.Context) (uint64, error) { return load() })
	})
	if err != nil {
		return 0, err
	}
	return value.(uint64), nil
}
