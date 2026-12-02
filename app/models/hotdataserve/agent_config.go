package hotdataserve

import (
	"context"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

var agentSettingsCache = sharedcache.NewFenced[pageConfig.AgentSettingsConfig]("agent-settings-config", cacheconfig.Current().PageConfig)

func GetAgentSettingsConfigCache() pageConfig.AgentSettingsConfig {
	value, err := agentSettingsCache.GetOrLoad(context.Background(), "", configFastCacheTTL, func(context.Context) (pageConfig.AgentSettingsConfig, error) { return pageConfig.GetAgentSettings() })
	if err != nil {
		slog.Error("cache load failed", "cache", "agentSettingsCache", "err", err)
	}
	return value
}

func ClearAgentSettingsConfigCache() { agentSettingsCache.Clear(context.Background()) }
