package moderationLog

import (
	"github.com/leancodebox/GooseForum/app/bundles/pageutil"
	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"gorm.io/gorm"
)

func Create(entity *Entity) error {
	return CreateWithDB(builder(), entity)
}

func CreateWithDB(tx *gorm.DB, entity *Entity) error {
	return tx.Create(entity).Error
}

type CursorPageQuery struct {
	Cursor, PageSize uint64
}

func CursorPage(q CursorPageQuery) ([]Entity, error) {
	var list []Entity
	q.PageSize = pageutil.DefaultPageSize(q.PageSize, uint64(20))
	b := builder()
	if q.Cursor > 0 {
		b.Where(queryopt.Lt("id", q.Cursor))
	}
	err := b.Limit(int(q.PageSize)).Order(queryopt.Desc("id")).Find(&list).Error
	return list, err
}
