package meiliconnect

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/meilisearch/meilisearch-go"
)

var (
	client = getClient()
)

func getClient() meilisearch.ServiceManager {
    url := preferences.Get("meilisearch.url")
    if url == "" {
        return nil
    }

    var options []meilisearch.Option
    options = append(options,
        meilisearch.WithCustomMaxIdleConns(preferences.GetInt("meilisearch.maxIdleConns", 10)),
        meilisearch.WithCustomMaxIdleConnsPerHost(preferences.GetInt("meilisearch.maxIdleConnsPerHost", 100)),
        meilisearch.WithCustomIdleConnTimeout(time.Duration(preferences.GetInt("meilisearch.connMaxLifetime", 30)) * time.Second),
        meilisearch.WithCustomRetries([]int{429, 502, 503}, uint8(preferences.GetInt("meilisearch.retries", 3))),
    )

    if key := preferences.Get("meilisearch.masterkey"); key != "" {
        options = append(options, meilisearch.WithAPIKey(key))
    }

    return meilisearch.New(url, options...)
}

func GetClient() meilisearch.ServiceManager {
	return client
}

func IsConfigured() bool {
	return client != nil
}

// IsAvailable 检查 Meilisearch 是否可用
func IsAvailable() bool {
	if client == nil {
		return false
	}
	_, err := client.Health(context.Background())
	return err == nil
}
