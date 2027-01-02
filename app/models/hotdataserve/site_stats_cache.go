package hotdataserve

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
)

var nextStatsRefresh atomic.Int64
var siteStats = configbroadcast.NewSnapshot("site.stats", loadSiteStats)

// StartForumSnapshots warms both snapshots before requests are admitted.
func StartForumSnapshots(parent context.Context) error {
	if err := categories.Start(parent, nil); err != nil {
		return err
	}
	return siteStats.Refresh(parent)
}

func loadSiteStats(ctx context.Context) (*vo.SiteStats, error) {
	nextStatsRefresh.Store(time.Now().Add(5 * time.Second).UnixNano())
	row, err := dailyStats.SiteTotals(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	return &vo.SiteStats{
		UserCount:       row.UserMaxID,
		UserMonthCount:  row.UserMonthCount,
		TopicMaxID:      row.TopicMaxID,
		TopicMonthCount: row.TopicMonthCount,
		PostMaxID:       row.PostMaxID,
	}, nil
}

func GetSiteStatisticsData() *vo.SiteStats {
	// The first reader refreshes. Concurrent readers keep the last good
	// snapshot, including during a database failure. No idle polling.
	now := time.Now()
	if due := nextStatsRefresh.Load(); now.UnixNano() >= due && nextStatsRefresh.CompareAndSwap(due, now.Add(5*time.Second).UnixNano()) {
		if err := siteStats.Refresh(context.Background()); err != nil {
			slog.Warn("refresh site statistics", "err", err)
		}
	}
	current := siteStats.Load()
	if current == nil {
		return nil
	}
	stats := *current
	stats.LinksCount = currentPageConfigs().linkCount
	return &stats
}
