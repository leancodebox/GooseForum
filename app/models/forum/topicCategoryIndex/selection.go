package topicCategoryIndex

import (
	"errors"
	"slices"
)

var (
	ErrCategoryRequired  = errors.New("at least one category is required")
	ErrTooManyCategories = errors.New("at most three categories are allowed")
)

// CanonicalTopicCategoryIDs enforces the persistence-level shape shared by
// every topic write path while preserving the selected main-category order.
func CanonicalTopicCategoryIDs(categoryIDs []uint64) ([]uint64, error) {
	ids := make([]uint64, 0, 3)
	for _, id := range categoryIDs {
		if id == 0 || slices.Contains(ids, id) {
			continue
		}
		if len(ids) == 3 {
			return nil, ErrTooManyCategories
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, ErrCategoryRequired
	}
	return ids, nil
}
