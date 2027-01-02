package moderationservice

import (
	"context"
	"log/slog"
	"slices"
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
	global, categoryIDs := ScopeForUser(userID)
	if !global && len(categoryIDs) == 0 {
		return false
	}
	return HasOpenReportsForScope(global, categoryIDs)
}

func HasOpenReportsForScope(global bool, categoryIDs []uint64) bool {
	if !global && len(categoryIDs) == 1 {
		return hasOpenReport(cacheKeyCategory(categoryIDs[0]), categoryIDs)
	}
	open, err := readOpenReports(context.Background(), global, categoryIDs)
	if err != nil {
		slog.Error("load scoped reports", "err", err)
	}
	return open
}

// A matching cursor needs no report SQL. Snapshots and changed scopes
// read current state directly, even if the invalidation signal was missed.
func ReportState(ctx context.Context, global bool, ids []uint64, after string) (string, bool, error) {
	var head string
	var err error
	if global {
		head, err = clientbroadcast.GlobalReportCursor(ctx)
	} else {
		head, err = clientbroadcast.CategoryCursor(ctx, ids)
	}
	if err != nil || head == after {
		return head, false, err
	}
	open, err := readOpenReports(ctx, global, ids)
	return head, open, err
}

func readOpenReports(ctx context.Context, global bool, ids []uint64) (bool, error) {
	if global {
		ids = allCategoryIDs()
	}
	for group := range slices.Chunk(ids, 500) {
		open, err := reports.HasOpenInCategories(ctx, group)
		if err != nil || open {
			return open, err
		}
	}
	return false, nil
}

func init() {
	clientbroadcast.RegisterInvalidator(clientbroadcast.CategoryKind, func(id uint64) { _ = statusCache.Delete(context.Background(), cacheKeyCategory(id)) })
}

func InvalidateTopic(topicID uint64) {
	topic := topics.GetSimple(topicID)
	for _, categoryID := range topic.CategoryIds {
		clientbroadcast.Record(clientbroadcast.Category(categoryID), clientbroadcast.Reports)
	}
}

func hasOpenReport(key string, categoryIDs []uint64) bool {
	value, err := statusCache.GetOrLoad(context.Background(), key, statusTTL, func(ctx context.Context) (bool, error) {
		return readOpenReports(ctx, false, categoryIDs)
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
