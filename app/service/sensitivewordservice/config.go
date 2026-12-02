package sensitivewordservice

import (
	"context"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

var configCache = sharedcache.New[pageConfig.SensitiveWordConfig]("sensitive-word-config", 1)

func ClearConfigCache() {
	configCache.Clear(context.Background())
}

func Config() pageConfig.SensitiveWordConfig {
	value, err := configCache.GetOrLoad(context.Background(), "", time.Minute, func(context.Context) (pageConfig.SensitiveWordConfig, error) { return loadConfig() })
	if err != nil {
		slog.Error("load moderation settings", "err", err)
		return pageConfig.SensitiveWordConfig{Enabled: true, Mode: pageConfig.ModerationAfterReview}
	}
	return value
}

func loadConfig() (pageConfig.SensitiveWordConfig, error) {
	config := pageConfig.GetConfigByPageType(pageConfig.SensitiveWordSettings, pageConfig.SensitiveWordConfig{
		Enabled: false,
		Mode:    pageConfig.ModerationAfterReview,
	})
	if config.Mode != pageConfig.ModerationVisibleThenReview {
		config.Mode = pageConfig.ModerationAfterReview
	}
	return config, nil
}

func Enabled() bool { return Config().Enabled }
