package storageprofile

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct{ db *gorm.DB }

func WithContext(ctx context.Context) Repository { return Repository{DB().WithContext(ctx)} }
func (r Repository) Connection(id string) (c Connection, err error) {
	err = r.db.First(&c, "id = ?", id).Error
	return
}

func (r Repository) Save(c *Connection) error          { return r.db.Save(c).Error }
func (r Repository) Settings() (s Settings, err error) { err = r.db.First(&s, 1).Error; return }
func (r Repository) Select(image, attachment string) error {
	return r.db.Model(&Settings{}).Where("id = 1").Updates(map[string]any{"image_connection_id": image, "attachment_connection_id": attachment}).Error
}

func (r Repository) SetArchived(id string, archived bool) error {
	res := r.db.Model(&Connection{}).Where("id = ?", id).Update("archived", archived)
	if res.Error == nil && res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

func (r Repository) OtherS3Locations(purpose string) (rows []Connection, err error) {
	err = r.db.Select("settings_json").Where("driver = 's3' AND purpose <> ?", purpose).Find(&rows).Error
	return
}

func (r Repository) PublicLocations(ids []string) (rows []Connection, err error) {
	err = r.db.Select("id,settings_json").Where("id IN ?", ids).Find(&rows).Error
	return
}

func (r Repository) Overview() (s Settings, rows []Connection, err error) {
	err = r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&s, 1).Error; err != nil {
			return err
		}
		return tx.Order("created_at,id").Find(&rows).Error
	})
	return
}

var ErrConflict = errors.New("storage settings changed or connection is in use")

func (r Repository) Change(rev uint64, f func(Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&Settings{}).Where("id=1 AND revision=?", rev).UpdateColumn("revision", gorm.Expr("revision + 1"))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrConflict
		}
		return f(Repository{tx})
	})
}

// Initialize claims the singleton before importing legacy data in the same transaction.
func (r Repository) Initialize(importLegacy func(Repository) error) error {
	if _, err := r.Settings(); err == nil {
		return nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	var insertErr error
	err := r.db.Transaction(func(tx *gorm.DB) error {
		settings := Settings{ID: 1, Revision: 1, ImageConnectionID: Database, AttachmentConnectionID: Database}
		insertErr = tx.Create(&settings).Error
		if insertErr != nil {
			return insertErr
		}
		return importLegacy(Repository{tx})
	})
	if insertErr != nil {
		if _, e := r.Settings(); e == nil {
			return nil
		}
	}
	return err
}

func (r Repository) HasLegacyS3Files() (bool, error) {
	var exists []int
	err := r.db.Table("file_data").Select("1").Where("storage_driver = ? AND storage_connection_id = ''", "s3").Limit(1).Scan(&exists).Error
	return len(exists) > 0, err
}

// The settings row advances in the same transaction as every profile change.
type VersionedConnection struct {
	Connection `gorm:"embedded"`
	Revision   uint64
}

func (r Repository) VersionedConnection(id string) (row VersionedConnection, err error) {
	err = r.db.Table("storage_connections AS c").Select("c.*, s.revision").Joins("JOIN storage_settings AS s ON s.id = 1").Where("c.id = ?", id).Take(&row).Error
	return
}

type WriteTarget struct {
	Use                 string `gorm:"column:target_purpose"`
	Target              string
	VersionedConnection `gorm:"embedded"`
}

// WriteTargets reads both selected profiles from one database snapshot.
func (r Repository) WriteTargets() ([]WriteTarget, error) {
	var rows []WriteTarget
	err := r.db.Raw(`SELECT t.target_purpose, t.target, t.revision, c.* FROM (
 SELECT 'image' AS target_purpose, image_connection_id AS target, revision FROM storage_settings WHERE id = 1
 UNION ALL
 SELECT 'attachment', attachment_connection_id, revision FROM storage_settings WHERE id = 1
 ) AS t LEFT JOIN storage_connections AS c ON c.id = t.target`).Scan(&rows).Error
	return rows, err
}
