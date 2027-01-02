package userservice

import (
	"context"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/userStatistics"
)

func TestActivityPublishesFirstSampleAndThrottlesLaterRequests(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&userStatistics.Entity{}); err != nil {
		t.Fatal(err)
	}
	row := userStatistics.Entity{UserId: 777001}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := userPublicProfileKey(row.UserId)
	t.Cleanup(func() {
		syncedActivity.Delete(ctx, key)
		userPublicProfileCache.Delete(ctx, key)
		db.Delete(&row)
	})
	if err := userPublicProfileCache.Set(ctx, key, UserPublicProfile{}, userPublicProfileTTL); err != nil {
		t.Fatal(err)
	}
	first := time.Now().UTC().Truncate(time.Second)
	check := func(at, want time.Time) {
		t.Helper()
		published, err := UpdateUserActivityAt(ctx, row.UserId, at)
		if err != nil {
			t.Fatal(err)
		}
		if at.Equal(first.Add(time.Second)) && published {
			t.Fatal("throttled activity was published")
		}
		profile, found, err := userPublicProfileCache.Get(ctx, key)
		if err != nil || !found || !profile.Stats.LastActiveTime.Equal(want) {
			t.Fatalf("profile timestamp %v, found %t, error %v; want %v", profile.Stats.LastActiveTime, found, err, want)
		}
		if stored := userStatistics.Get(row.UserId).LastActiveTime; !stored.Equal(want) {
			t.Fatalf("database timestamp %v, want %v", stored, want)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := UpdateUserActivityAt(canceled, row.UserId, first); err != context.Canceled {
		t.Fatalf("canceled activity returned %v", err)
	}
	check(first, first)
	check(first.Add(time.Second), first)
	// A fresh process has its own throttle. Delayed samples cannot move time backwards.
	syncedActivity.Delete(ctx, key)
	check(first.Add(-time.Minute), first)
	syncedActivity.Delete(ctx, key)
	next := first.Add(userActivitySyncInterval)
	check(next, next)
}
