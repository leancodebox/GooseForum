package sensitivewordservice

import (
	"context"
	"errors"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func ClearConfigCache() { _ = hotdataserve.PageConfigsChanged(context.Background()) }

func Config() pageConfig.SensitiveWordConfig {
	config, err := ReviewConfig()
	if err != nil {
		return pageConfig.SensitiveWordConfig{Enabled: true, Mode: pageConfig.ModerationAfterReview}
	}
	return config
}

func ReviewConfig() (pageConfig.SensitiveWordConfig, error) {
	config, err := hotdataserve.SensitiveWordSettings()
	if err != nil {
		return config, err
	}
	switch config.Provider {
	case "", "local":
		config.Provider = "local"
	case "external":
		config.Enabled = true
	default:
		return config, errors.New("unknown moderation provider")
	}
	if config.Mode != pageConfig.ModerationVisibleThenReview {
		config.Mode = pageConfig.ModerationAfterReview
	}
	return config, nil
}

func Enabled() bool { return Config().Enabled }
