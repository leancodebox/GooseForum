package sensitivewordservice

import (
	"context"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func ClearConfigCache() { _ = hotdataserve.PageConfigsChanged(context.Background()) }

func Config() pageConfig.SensitiveWordConfig {
	config := hotdataserve.SensitiveWordSettings()
	if config.Mode != pageConfig.ModerationVisibleThenReview {
		config.Mode = pageConfig.ModerationAfterReview
	}
	return config
}

func Enabled() bool { return Config().Enabled }
