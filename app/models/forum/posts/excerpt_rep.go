package posts

import (
	"context"

	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"gorm.io/gorm"
)

type ExcerptBody struct {
	Content       string
	SourceVersion uint8
}

func excerptFirstPost(ctx context.Context, source topics.ExcerptSource) *gorm.DB {
	return builder().WithContext(ctx).Model(&Entity{}).
		Where(queryopt.Eq("id", source.PostID)).
		Where(queryopt.Eq("topic_id", source.TopicID)).
		Where(queryopt.Eq("post_no", 1)).
		Where(queryopt.Eq("moderation_version", source.PostVersion)).
		Where(queryopt.Eq("process_status", 0)).
		Where(queryopt.In("moderation_status", []string{"none", "approved"}))
}

func excerptSource(ctx context.Context, source topics.ExcerptSource) *gorm.DB {
	topic := topics.ExcerptTopicQuery(ctx, source).Select("id")
	return excerptFirstPost(ctx, source).Where("topic_id IN (?)", topic)
}

func ExcerptSourceCurrent(ctx context.Context, source topics.ExcerptSource) (bool, error) {
	var row struct{ Id uint64 }
	result := excerptSource(ctx, source).Find(&row)
	return result.RowsAffected > 0, result.Error
}

func GetExcerptBody(ctx context.Context, source topics.ExcerptSource) (ExcerptBody, error) {
	var body ExcerptBody
	err := excerptSource(ctx, source).Find(&body).Error
	return body, err
}

// Recheck both revisions in the UPDATE because generation can outlast an edit or review.
func UpdateTopicExcerpt(ctx context.Context, source topics.ExcerptSource, value string) (bool, error) {
	post := excerptFirstPost(ctx, source).Select("id")
	result := topics.ExcerptTopicQuery(ctx, source).
		Where("first_post_id IN (?)", post).
		UpdateColumn("excerpt", value)
	return result.RowsAffected > 0, result.Error
}
