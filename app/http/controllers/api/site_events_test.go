package api

import (
	"slices"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
)

func TestCategorySubscriptionBound(t *testing.T) {
	ids := make([]uint64, maxEventCategoryScopes+1)
	for i := range ids {
		ids[i] = uint64(i + 1)
	}
	base := []clientbroadcast.Scope{clientbroadcast.Site(), clientbroadcast.User(7)}
	exact := appendEventCategoryScopes(slices.Clone(base), slices.Values(ids[:maxEventCategoryScopes]))
	if len(exact) != 2+maxEventCategoryScopes || exact[len(exact)-1] != clientbroadcast.Category(ids[maxEventCategoryScopes-1]) {
		t.Fatal("bounded category subscriptions lost a scope")
	}
	broad := appendEventCategoryScopes(slices.Clone(base), slices.Values(ids))
	if !slices.Equal(broad, append(base, clientbroadcast.AllCategories())) {
		t.Fatal("large category scope retained individual subscriptions")
	}
}
