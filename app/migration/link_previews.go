package migration

import (
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/posts"
	"github.com/leancodebox/GooseForum/app/service/oneboxservice"
	"gorm.io/gorm"
)

// Keep the legacy table intact for rollback. This is its only reader.
func migrateLinkPreviews(db *gorm.DB, domains []string) error {
	if len(domains) == 0 || !db.Migrator().HasTable("onebox_cache") {
		return nil
	}
	now := time.Now()
	var batch []posts.Entity
	return db.Where("link_previews IS NULL AND rendered_html LIKE ?", "%data-onebox%").
		Select("id", "moderation_version", "rendered_html").
		FindInBatches(&batch, 100, func(tx *gorm.DB, _ int) error {
			var keys []string
			byPost := make(map[uint64][]string)
			for _, post := range batch {
				ids := oneboxservice.CandidateKeys(post.RenderedHTML, domains)
				byPost[post.Id] = ids
				keys = append(keys, ids...)
			}
			if len(keys) == 0 {
				return nil
			}
			var rows []posts.LinkPreview
			if err := tx.Table("onebox_cache").Select("url_hash", "title", "description").
				Where("url_hash IN ? AND expires_at > ? AND title <> ?", keys, now, "").Find(&rows).Error; err != nil {
				return err
			}
			snapshots := make(map[string]posts.LinkPreview, len(rows))
			for _, row := range rows {
				snapshots[row.URLHash] = row
			}
			for _, post := range batch {
				var matched []posts.LinkPreview
				for _, key := range byPost[post.Id] {
					if row, ok := snapshots[key]; ok {
						matched = append(matched, row)
					}
				}
				if len(matched) > 0 {
					if err := posts.SaveLinkPreviewsWithDB(tx.Where("link_previews IS NULL"), post.Id, post.ModerationVersion, matched); err != nil {
						return err
					}
				}
			}
			return nil
		}).Error
}
