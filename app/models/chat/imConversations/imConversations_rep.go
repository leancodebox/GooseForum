package imConversations

import (
	"github.com/samber/lo"
)

func GetByIds(ids []uint64) (entities []*Entity) {
	if len(ids) == 0 {
		return
	}
	builder().Where("id IN ?", ids).Find(&entities)
	return
}

func GetMapByIds(ids []uint64) map[uint64]*Entity {
	return lo.KeyBy(GetByIds(ids), func(v *Entity) uint64 {
		return v.Id
	})
}
