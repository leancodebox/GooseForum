// Package cacheconfig owns the capacity policy for bounded server-side caches.
package cacheconfig

import (
	"math"
	"runtime/debug"

	"github.com/KimMachineGun/automemlimit/memlimit"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

// Capacities contains entry limits, not memory sizes.
type Capacities struct {
	DefaultLocal          uint64
	TopicList             uint64
	Category              uint64
	SiteStatistics        uint64
	UserInfo              uint64
	UserPublicProfile     uint64
	UserActivity          uint64
	RolePermission        uint64
	AccessGroupMembers    uint64
	AccessGroupGrants     uint64
	UnreadStatus          uint64
	UserEventChannels     uint64
	CategoryEventChannels uint64
	ModerationStatus      uint64
	ConversationAccess    uint64
	BadgeDefinitions      uint64
	SEOXML                uint64
}

var current = startupCapacities()

func startupCapacities() Capacities {
	host, _ := memlimit.FromSystem()
	container, _ := memlimit.FromCgroup()
	return forBudget(budgetMiB(host, container, debug.SetMemoryLimit(-1), preferences.GetInt64("cache.memoryBudgetMiB")))
}

// A negative SetMemoryLimit argument only reads the runtime's soft limit.
// Unknown limits must not turn an unbounded process into the largest tier.
func budgetMiB(host, container uint64, goLimit, configured int64) uint64 {
	limit := uint64(math.MaxInt64)
	for _, n := range []uint64{host, container, uint64(goLimit)} {
		if n > 0 {
			limit = min(limit, n)
		}
	}
	if configured > 0 && uint64(configured) <= (math.MaxInt64>>20) {
		limit = min(limit, uint64(configured)<<20)
	}
	if limit == math.MaxInt64 {
		return 512
	}
	return min(32768, max(1, limit>>20))
}

func forBudget(mib uint64) Capacities {
	// Keep the previous entry limits at 512 MiB. Cap large projections sooner
	// than small per-user markers. Singleton snapshots do not scale with RAM.
	scale := func(base, maxFactor uint64) uint64 {
		return max(1, base*min(mib, 512*maxFactor)/512)
	}
	return Capacities{
		DefaultLocal:          2048,
		TopicList:             scale(512, 2),
		Category:              4,
		SiteStatistics:        4,
		UserInfo:              scale(2048, 8),
		UserPublicProfile:     scale(1024, 4),
		UserActivity:          scale(8192, 16),
		RolePermission:        scale(256, 4),
		AccessGroupMembers:    scale(2048, 8),
		AccessGroupGrants:     scale(512, 4),
		UnreadStatus:          scale(2048, 32),
		UserEventChannels:     scale(2048, 64),
		CategoryEventChannels: scale(256, 64),
		ModerationStatus:      scale(2048, 8),
		ConversationAccess:    scale(4096, 16),
		BadgeDefinitions:      4,
		SEOXML:                scale(128, 1),
	}
}

// Current returns the process cache capacity policy.
func Current() Capacities {
	return current
}
