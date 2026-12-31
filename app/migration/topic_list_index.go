package migration

import (
	"slices"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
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

// SQLite already upgraded in version 36. AutoMigrate creates the covering
// index on new installs but does not extend a same-named existing index.
func migrateServerTopicListIndex(db *gorm.DB) error {
	const columns = "(status, process_status, pin_weight DESC, updated_at DESC, id DESC, main_category_id, deleted_at)"
	if db.Dialector.Name() == "sqlite" {
		return pageConfig.SyncMigrationVersionWithDB(db, 37)
	}
	indexes, err := db.Migrator().GetIndexes(&topics.Entity{})
	if err != nil {
		return err
	}
	for _, idx := range indexes {
		if idx.Name() == "idx_topics_list_default" && slices.Contains(idx.Columns(), "main_category_id") && slices.Contains(idx.Columns(), "deleted_at") {
			return pageConfig.SyncMigrationVersionWithDB(db, 37)
		}
	}
	if db.Dialector.Name() == "mysql" {
		// MySQL DDL implicitly commits. Use a single ALTER and recognize the
		// completed index above when retrying after a version write failure.
		if err := db.Exec("ALTER TABLE topics DROP INDEX idx_topics_list_default, ADD INDEX idx_topics_list_default " + columns).Error; err != nil {
			return err
		}
		return pageConfig.SyncMigrationVersionWithDB(db, 37)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := pageConfig.SyncMigrationVersionWithDB(tx, 37); err != nil {
			return err
		}
		// Build before taking the exclusive lock needed to swap indexes.
		if err := tx.Exec("CREATE INDEX idx_topics_list_default_v37 ON topics " + columns).Error; err != nil {
			return err
		}
		if err := tx.Exec("DROP INDEX idx_topics_list_default").Error; err != nil {
			return err
		}
		return tx.Exec("ALTER INDEX idx_topics_list_default_v37 RENAME TO idx_topics_list_default").Error
	})
}
