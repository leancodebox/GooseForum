package topics

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"gorm.io/gorm"
)

type ExcerptSource struct {
	TopicID, TopicVersion uint64
	PostID, PostVersion   uint64
	CategoryID            uint64
}

// ExcerptTopicQuery binds the excerpt to the published revision and its guest-readable category.
func ExcerptTopicQuery(ctx context.Context, source ExcerptSource) *gorm.DB {
	return builder().WithContext(ctx).Model(&Entity{}).
		Where(queryopt.Eq("id", source.TopicID)).
		Where(queryopt.Eq("moderation_version", source.TopicVersion)).
		Where(queryopt.Eq("first_post_id", source.PostID)).
		Where(queryopt.Eq("main_category_id", source.CategoryID)).
		Where(queryopt.Eq("status", 1)).
		Where(queryopt.Eq("process_status", 0)).
		Where(queryopt.In("moderation_status", []string{"none", "approved"}))
}
