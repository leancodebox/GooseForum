package users

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

// SearchRow is the projection needed to maintain the public search index.
type SearchRow struct {
	Id                uint64
	Username          string
	Nickname          string
	RestrictionStatus string
	RestrictionUntil  *time.Time
	DeletedAt         gorm.DeletedAt
}

func SearchIndexBatch(ctx context.Context, after uint64, since time.Time) ([]SearchRow, error) {
	q := builder().WithContext(ctx).Model(&EntityComplete{}).Where("id > ?", after)
	if !since.IsZero() {
		q = q.Unscoped().Where("updated_at >= ? OR deleted_at >= ?", since, since)
	}
	var rows []SearchRow
	err := q.Order("id ASC").Limit(500).Find(&rows).Error
	return rows, err
}

func SearchIndexRow(ctx context.Context, id uint64) (SearchRow, error) {
	var row SearchRow
	err := builder().WithContext(ctx).Unscoped().Model(&EntityComplete{}).Where("id = ?", id).Take(&row).Error
	return row, err
}

type SearchScope uint8

const (
	DirectorySearch SearchScope = iota
	MentionSearch
	AdminNameSearch
	AdminIDSearch
)

func SearchNames(ctx context.Context, term string, scope SearchScope, offset, limit int) ([]SearchRow, error) {
	statuses := []string{"", RestrictionNormal}
	if scope == MentionSearch {
		statuses = append(statuses, RestrictionSuspended)
	}
	prefix := strings.ToLower(term)
	pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(prefix) + "%"
	var rows []SearchRow
	q := builder().WithContext(ctx).Model(&EntityComplete{})
	if scope == DirectorySearch || scope == MentionSearch {
		q = q.Where("restriction_status IN ? OR restriction_until <= ?", statuses, time.Now())
	}
	// Keep the indexed username range for the high-frequency mention fallback.
	if scope == AdminIDSearch {
		q = q.Where("id = ?", term)
	} else if scope == MentionSearch && utf8.RuneCountInString(term) == len(term) {
		q = q.Where("username_lower >= ? AND username_lower < ?", prefix, prefix+"~")
	} else {
		q = q.Where("username_lower LIKE ? ESCAPE '!' OR LOWER(nickname) LIKE ? ESCAPE '!'", pattern, pattern)
	}
	err := q.Order("username_lower ASC, id ASC").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, err
}
