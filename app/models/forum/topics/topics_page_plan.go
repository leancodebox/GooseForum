package topics

import (
	"database/sql"
	"errors"

	"gorm.io/gorm"
)

const (
	deepPageThreshold = 32 // zero-based page
	sqlitePrimaryKeys = "topics AS topics NOT INDEXED"
)

type topicPagePlan struct {
	category       categoryPlan
	sparseAudience bool
	lateLookup     bool
}

func planTopicPage(conn *gorm.DB, q PageQuery) (topicPagePlan, error) {
	dialect := conn.Dialector.Name()
	plan := topicPagePlan{
		category:       automaticJoin,
		sparseAudience: dialect == "sqlite" && q.FilterAudience && q.SparseAudience,
	}
	if plan.sparseAudience {
		return plan, nil
	}
	if q.CategoryId == 0 {
		// Skip IDs in the covering index before reading a deep default page.
		plan.lateLookup = q.Page >= deepPageThreshold && q.FilterStatus &&
			(q.Sort == "" || q.Sort == "latest") && q.UserId == 0 && q.Search == ""
		return plan, nil
	}
	// For selective filters or deep category pages let MySQL choose the
	// driving table instead of forcing a global ordered scan.
	if dialect == "mysql" && (!q.FilterStatus || q.Search != "" ||
		q.UserId != 0 || q.QuestionFilter != "" || q.Page >= deepPageThreshold ||
		(q.FilterAudience && q.SparseAudience)) {
		return plan, nil
	}
	category, err := topicCategoryPlan(conn, q.CategoryId, q.Sort)
	if err != nil {
		return topicPagePlan{}, err
	}
	plan.category = category
	plan.lateLookup = category == categoryIDs
	return plan, nil
}

func (plan topicPagePlan) applyCategory(b *gorm.DB, id uint64) *gorm.DB {
	if id == 0 {
		return b
	}
	const membership = " topic_category_index category_idx ON category_idx.topic_id = topics.id AND category_idx.category_id = ? AND category_idx.effective = 1"
	switch b.Dialector.Name() {
	case "sqlite":
		if plan.category == categoryRows || plan.category == categoryIDs {
			b = b.Table(sqlitePrimaryKeys)
		}
	case "mysql":
		if plan.category == globalOrder {
			return b.Joins("STRAIGHT_JOIN"+membership, id)
		}
	case "postgres":
		switch plan.category {
		case categoryRows:
			return b.Where("topics.id = ANY(ARRAY(SELECT topic_id FROM topic_category_index WHERE effective = 1 AND category_id = ?))", id)
		case categoryIDs:
			// OFFSET 0 keeps the membership lookup first even when the planner
			// expects many matches near the head of the global sort index.
			return b.Table(`(SELECT t.* FROM topic_category_index m CROSS JOIN LATERAL
                (SELECT * FROM topics WHERE id = m.topic_id OFFSET 0) t
                WHERE m.category_id = ? AND m.effective = 1) AS topics`, id)
		}
	}
	return b.Joins("JOIN"+membership, id)
}

func (plan topicPagePlan) applyAudience(b *gorm.DB, q PageQuery) *gorm.DB {
	if plan.sparseAudience {
		// SQLite can use the main-category index instead of scanning global order.
		return b.Table(sqlitePrimaryKeys).
			Where("topics.id IN (SELECT id FROM topics WHERE main_category_id IN ?)", q.ReadableCategoryIds)
	}
	return applyAudienceFilter(b, q.ReadableCategoryIds, q.FilterAudience)
}

// Keep large text fields out of the temporary sort and fetch only the selected page.
func topicsByPageIDs(conn, ids *gorm.DB, columns string) *gorm.DB {
	if conn.Dialector.Name() == "sqlite" {
		return conn.Table(sqlitePrimaryKeys).Select(columns).Where("topics.id IN (?)", ids)
	}
	return conn.Table(tableName).Select(columns).Joins("JOIN (?) page_ids ON page_ids.id = topics.id", ids)
}

type categoryPlan uint8

const (
	automaticJoin categoryPlan = iota
	globalOrder
	categoryRows
	categoryIDs
)

// Sample the 257th newest membership. If IDs look old, check the actual
// sort order too: older topics can still dominate by activity or views.
// Skip the ranking probe for small sets. For larger sets sample
// beyond the first page so a few pinned rows cannot force a global scan.
// These estimates only select a plan. The page query enforces all filters.
func topicCategoryPlan(conn *gorm.DB, categoryID uint64, sort string) (categoryPlan, error) {
	const recent = `
        WHEN topic_id > coalesce((SELECT max(id) FROM topics WHERE id >= 32768), 32768) - 32768
        THEN 1`
	const small = `
        WHEN NOT EXISTS (
            SELECT 1 FROM topic_category_index WHERE effective = 1 AND category_id = ?
            LIMIT 1 OFFSET 4096
        ) THEN 0`
	dialect := conn.Dialector.Name()
	checks := recent + small
	if dialect == "mysql" {
		// STRAIGHT_JOIN can exhaust the global index looking for one more
		// row on the last page, even when all memberships are recent.
		checks = small + recent
	}
	probe := "SELECT CASE" + checks + `
        WHEN EXISTS (
            SELECT 1 FROM (
                SELECT topics.id FROM topics WHERE status = 1 AND process_status = 0
                ORDER BY ` + pageOrder(sort) + ` LIMIT 1024 OFFSET 20
            ) ranked CROSS JOIN topic_category_index m
            WHERE m.topic_id = ranked.id AND m.effective = 1 AND m.category_id = ?
            LIMIT 1 OFFSET 2
        ) THEN 1 ELSE 2 END
        FROM topic_category_index WHERE effective = 1 AND category_id = ?
        ORDER BY topic_id DESC LIMIT 1 OFFSET 256`
	var sample int
	err := conn.Raw(probe, categoryID, categoryID, categoryID).Row().Scan(&sample)
	if errors.Is(err, sql.ErrNoRows) {
		return categoryRows, nil
	}
	if err != nil || sample == 1 {
		return globalOrder, err
	}
	// At most 4096 memberships. PostgreSQL can use a small primary-key
	// array without paying JIT setup for a misestimated lateral join.
	if sample == 0 {
		switch dialect {
		case "mysql":
			return automaticJoin, nil
		case "postgres":
			return categoryRows, nil
		}
	}
	return categoryIDs, nil
}
