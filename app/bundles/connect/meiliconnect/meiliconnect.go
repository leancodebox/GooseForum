package meiliconnect

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/meilisearch/meilisearch-go"
)

var (
	client = getClient()
)

func getClient() meilisearch.ServiceManager {
	// The test database is isolated; its account and topic changes must not be
	// sent to a developer's configured indexes. Integration tests inject a client.
	if preferences.IsTestMode() {
		return nil
	}
	url := preferences.Get("meilisearch.url")
	if url == "" {
		return nil
	}
	if preferences.Get("meilisearch.masterkey") != "" {
		key := meilisearch.WithAPIKey(preferences.Get("meilisearch.masterkey"))
		return meilisearch.New(url, key)
	}

	return meilisearch.New(url)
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
