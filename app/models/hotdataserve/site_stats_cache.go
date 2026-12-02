package hotdataserve

import (
	"context"
	"log/slog"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/localcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/http/controllers/vo"
	"github.com/leancodebox/GooseForum/app/models/forum/dailyStats"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/samber/lo"
)

const siteStatsCacheTTL = 5 * time.Second

var siteStatisticsDataCache = localcache.New[*vo.SiteStats]("site-statistics", cacheconfig.Current().SiteStatistics)

func GetSiteStatisticsData() *vo.SiteStats {
	value, err := siteStatisticsDataCache.GetOrLoad(context.Background(), "", siteStatsCacheTTL, func(context.Context) (*vo.SiteStats, error) {
		res := GetFriendLinksConfigCache()
		linksCount := lo.SumBy(res, func(group pageConfig.FriendLinksGroup) int {
			return len(group.Links)
		})
		return &vo.SiteStats{
			UserCount:       users.GetMaxId(),
			UserMonthCount:  dailyStats.GetCurrentMonthSum(dailyStats.StatTypeRegCount),
			TopicMaxID:      topics.GetMaxId(),
			TopicMonthCount: dailyStats.GetCurrentMonthSum(dailyStats.StatTypeTopicCount),
			PostMaxID:       posts.GetMaxId(),
			LinksCount:      linksCount,
		}, nil
	})
	if err != nil {
		slog.Error("cache load failed", "cache", "siteStatisticsDataCache", "err", err)
	}
	return value
}
