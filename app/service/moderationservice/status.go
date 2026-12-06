package moderationservice

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/reports"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

const statusTTL = time.Minute

var statusCache = sharedcache.New[bool]("moderation-status", cacheconfig.Current().ModerationStatus)

func HasOpenReports(userID uint64) bool {
	if userID == 0 {
		return false
	}
	if !CanAccessModeration(userID) {
		return false
	}
	global, categoryIDs := ScopeForUser(userID)
	return HasOpenReportsForScope(global, categoryIDs)
}

func HasOpenReportsForScope(global bool, categoryIDs []uint64) bool {
	if global {
		categoryIDs = allCategoryIDs()
	}
	for _, categoryID := range categoryIDs {
		if hasOpenReport(cacheKeyCategory(categoryID), []uint64{categoryID}) {
			return true
		}
	}
	return false
}

func init() {
	clientbroadcast.RegisterInvalidator(clientbroadcast.CategoryKind, func(id uint64) { _ = statusCache.Delete(context.Background(), cacheKeyCategory(id)) })
}

func InvalidateTopic(topicID uint64) {
	topic := topics.GetSimple(topicID)
	for _, categoryID := range topic.CategoryIds {
		clientbroadcast.Publish(clientbroadcast.Category(categoryID))
	}
}

func hasOpenReport(key string, categoryIDs []uint64) bool {
	value, err := statusCache.GetOrLoad(context.Background(), key, statusTTL, func(context.Context) (bool, error) {
		rows := reports.CursorPage(reports.CursorPageQuery{
			Status:           reports.StatusOpen,
			ScopeCategoryIDs: categoryIDs,
			PageSize:         1,
		})
		return len(rows) > 0, nil
	})
	if err != nil {
		slog.Error("cache load failed", "cache", "statusCache", "err", err)
	}
	return value
}

func cacheKeyCategory(categoryID uint64) string {
	return "moderation:reports:category:" + strconv.FormatUint(categoryID, 10)
}

func allCategoryIDs() []uint64 {
	categories := hotdataserve.GetCategory()
	ids := make([]uint64, 0, len(categories))
	for _, item := range categories {
		if item != nil && item.Id > 0 {
			ids = append(ids, item.Id)
		}
	}
	return ids
}
