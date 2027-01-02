package hotdataserve

import (
	"context"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/configbroadcast"
	"github.com/leancodebox/GooseForum/app/models/forum/category"
	"github.com/samber/lo"
)

type categorySnapshot struct {
	list []*category.Entity
	byID map[uint64]*category.Entity
}

var categories = configbroadcast.NewSnapshot("category.changed", loadCategories)

func loadCategories(ctx context.Context) (*categorySnapshot, error) {
	list, err := category.AllWithContext(ctx)
	if err != nil {
		return nil, err
	}
	return &categorySnapshot{
		list: list,
		byID: lo.KeyBy(list, func(v *category.Entity) uint64 { return v.Id }),
	}, nil
}

// The server loads this snapshot before opening the startup gate.
// Callers must treat the list, map and their entries as read-only.
func GetCategory() []*category.Entity {
	if s := categories.Load(); s != nil {
		return s.list
	}
	return nil
}

func CategoryMap() map[uint64]*category.Entity {
	if s := categories.Load(); s != nil {
		return s.byID
	}
	return nil
}

func GetCleanCategoryById(id uint64) *category.Entity {
	return CategoryMap()[id]
}

func ClearCategoryCache() error {
	err := categories.Changed(context.Background())
	ClearTopicListCache()
	return err
}

func ClearTopicWriteCaches(categoryCountsChanged bool) {
	ClearTopicListCache()
	if categoryCountsChanged {
		categories.ScheduleRefresh(time.Second)
	}
}
