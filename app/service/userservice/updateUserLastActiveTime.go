package userservice

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/cacheconfig"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
)

const userActivitySyncInterval = time.Minute

// Each process publishes at most one activity sample per user per interval.
var syncedActivity = sharedcache.NewLocal[struct{}]("user-activity", cacheconfig.Current().UserActivity)

func UpdateUserActivityAt(ctx context.Context, userID uint64, activeTime time.Time) error {
	if userID == 0 {
		return nil
	}
	if activeTime.IsZero() {
		activeTime = time.Now()
	}
	key := userPublicProfileKey(userID)
	_, err := syncedActivity.GetOrLoad(ctx, key, userActivitySyncInterval, func(ctx context.Context) (struct{}, error) {
		if err := userStatistics.UpdateUserActivity(ctx, userID, activeTime); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, touchUserPublicProfileActivity(ctx, key, activeTime)
	})
	return err
}
