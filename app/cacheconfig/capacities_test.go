package cacheconfig

import (
	"math"
	"testing"
)

func TestBaselineCapacities(t *testing.T) {
	got := forBudget(512)
	want := Capacities{
		DefaultLocal:          2048,
		TopicList:             512,
		Category:              4,
		SiteStatistics:        4,
		UserInfo:              2048,
		UserPublicProfile:     1024,
		UserActivity:          8192,
		RolePermission:        256,
		AccessGroupMembers:    2048,
		AccessGroupGrants:     512,
		UnreadStatus:          2048,
		UserEventChannels:     2048,
		CategoryEventChannels: 256,
		ModerationStatus:      2048,
		ConversationAccess:    4096,
		BadgeDefinitions:      4,
		SEOXML:                128,
	}
	if got != want {
		t.Fatalf("baseline = %+v, want %+v", got, want)
	}
}

func TestBudgetLimits(t *testing.T) {
	for _, tc := range []struct {
		host, container uint64
		runtime, manual int64
		want            uint64
	}{
		{0, 0, math.MaxInt64, 0, 512},
		{8 << 30, 0, math.MaxInt64, 0, 8192},
		{8 << 30, 1 << 30, math.MaxInt64, 4096, 1024},
		{8 << 30, 1 << 30, 256 << 20, 0, 256},
		{8 << 30, 1 << 30, 768 << 20, 128, 128},
		{0, 0, math.MaxInt64, 1024, 1024},
		{64 << 30, 0, math.MaxInt64, 0, 32768},
	} {
		if got := budgetMiB(tc.host, tc.container, tc.runtime, tc.manual); got != tc.want {
			t.Errorf("%+v: got %d", tc, got)
		}
	}
}

func TestCapacityGrowth(t *testing.T) {
	for _, mib := range []uint64{128, 512, 1024, 8192, 32768} {
		c := forBudget(mib)
		if c.UserEventChannels != 4*mib || c.CategoryEventChannels != mib/2 || c.TopicList != min(mib, 1024) || c.UserPublicProfile != min(2*mib, 4096) || c.SiteStatistics != 4 {
			t.Fatal(mib, c)
		}
	}
	if c := forBudget(1); c.SEOXML == 0 || c.CategoryEventChannels == 0 {
		t.Fatal(c)
	}
}
