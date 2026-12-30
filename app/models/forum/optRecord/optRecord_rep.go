package optRecord

import (
	"github.com/leancodebox/GooseForum/app/bundles/pageutil"
	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
)

func Create(entity *Entity) int64 {
	result := builder().Create(entity)
	return result.RowsAffected
}

type PageQuery struct {
	Page, PageSize int
	OptUserId      uint64
	OptType        int
	TargetType     int
	TargetId       int
}

type PageResult struct {
	Page     int
	PageSize int
	Total    int64
	Data     []Entity
}

func Page(q PageQuery) (PageResult, error) {
	q.Page = max(q.Page-1, 0)
	q.PageSize = pageutil.DefaultPageSize(q.PageSize, 10)
	b := builder()
	if q.OptUserId != 0 {
		b.Where(queryopt.Eq(fieldOptUserId, q.OptUserId))
	}
	if q.OptType != 0 {
		b.Where(queryopt.Eq(fieldOptType, q.OptType))
	}
	if q.TargetType != 0 {
		b.Where(queryopt.Eq(fieldTargetType, q.TargetType))
	}

	if q.TargetId != 0 {
		b.Where(queryopt.Eq(fieldTargetId, q.TargetId))
	}
	page := PageResult{Page: q.Page, PageSize: q.PageSize}
	if err := b.Count(&page.Total).Error; err != nil {
		return PageResult{}, err
	}
	err := b.Limit(q.PageSize).Offset(q.PageSize * q.Page).Order("id desc").Find(&page.Data).Error
	return page, err
}
