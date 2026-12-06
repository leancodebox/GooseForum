package urlconfig

import (
	"context"
	"strings"
	"sync/atomic"

	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
)

var storageProfiles atomic.Bool

func EnableStorageProfiles() { storageProfiles.Store(true) }
func PublicStorageURLs(ids []string) map[string]string {
	urls := map[string]string{}
	if !storageProfiles.Load() || len(ids) == 0 {
		return urls
	}
	rows, err := p.WithContext(context.Background()).PublicLocations(ids)
	if err == nil {
		for _, c := range rows {
			urls[c.ID] = c.Location.PublicURL
		}
	}
	return urls
}

func ConnectionFilePath(driver, id, name string, urls map[string]string) string {
	if !storageProfiles.Load() {
		return StoredFilePath(driver, name)
	}
	if driver == "s3" {
		id = p.ResolveID(driver, id)
		if urls == nil {
			urls = PublicStorageURLs([]string{id})
		}
		if base := strings.TrimRight(strings.TrimSpace(urls[id]), "/"); base != "" {
			return base + "/" + strings.TrimLeft(name, "/")
		}
	}
	return FilePath(name)
}
