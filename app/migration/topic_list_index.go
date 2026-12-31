package migration

import (
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"gorm.io/gorm"
)

// Keep the common index prefix and name so subsequent AutoMigrate runs leave
// the SQLite index in place. Visibility checks need no topic table lookup.
func migrateTopicListIndex(db *gorm.DB) error {
	if db.Dialector.Name() != "sqlite" {
		return pageConfig.SyncMigrationVersionWithDB(db, 36)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// Claim version 36 before the expensive rebuild. A failed rebuild
		// rolls back both the version and the original index.
		if err := pageConfig.SyncMigrationVersionWithDB(tx, 36); err != nil {
			return err
		}
		if err := tx.Exec("DROP INDEX IF EXISTS idx_topics_list_default").Error; err != nil {
			return err
		}
		return tx.Exec(`CREATE INDEX idx_topics_list_default ON topics (
            status, process_status, pin_weight DESC, updated_at DESC, id DESC,
            main_category_id, deleted_at
        )`).Error
	})
}
