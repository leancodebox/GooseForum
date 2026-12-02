package hotdataserve

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

var trustCache = sharedcache.New[pageConfig.TrustConfig]("trust-settings", 1)

func GetTrustSettings() (pageConfig.TrustConfig, error) {
	return trustCache.GetOrLoad(context.Background(), "", configFastCacheTTL, func(context.Context) (pageConfig.TrustConfig, error) { return pageConfig.GetTrustSettings() })
}
func ClearTrustSettingsCache() { trustCache.Clear(context.Background()) }
