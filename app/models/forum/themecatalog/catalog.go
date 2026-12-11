package themecatalog

import (
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Entity stores the installed version index and the two release pointers together.
type Entity struct {
	ID         uint64 `gorm:"primaryKey;autoIncrement:false"`
	Generation uint64 `gorm:"not null;default:0"`
	Catalog    string `gorm:"type:text;not null"`
}

func (Entity) TableName() string { return "site_theme_catalog" }

var ErrConflict = errors.New("theme catalog changed")

func Read() (Entity, error) {
	var row Entity
	err := dbconnect.Connect().First(&row, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Entity{}, nil
	}
	return row, err
}

type Profile struct {
	Digest     string `gorm:"primaryKey;size:64"`
	ValuesJSON string `gorm:"size:262144;not null"`
}

func (Profile) TableName() string { return "site_theme_profile" }

type Release struct {
	Revision     uint64 `gorm:"primaryKey;autoIncrement:false"`
	Digest       string `gorm:"size:64;not null"`
	ValuesJSON   string `gorm:"size:262144;not null"`
	SettingsJSON string `gorm:"size:262144;not null"`
	SlotsJSON    string `gorm:"size:4194304"`
	BindingsJSON string `gorm:"size:4194304"`
	SettingsHash string `gorm:"size:64;not null"`
}

func (Release) TableName() string { return "site_theme_release" }

func Values(digest string) (string, error) {
	var row Profile
	err := dbconnect.Connect().Where("digest = ?", digest).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "{}", nil
	}
	return row.ValuesJSON, err
}
func Published(revision uint64) (Release, error) {
	var row Release
	err := dbconnect.Connect().Where("revision = ?", revision).Take(&row).Error
	return row, err
}

type Plugins struct {
	Theme string `gorm:"primaryKey;size:64"`
	Data  string `gorm:"size:4194304;not null"`
}

func (Plugins) TableName() string { return "site_theme_plugins" }
func PluginData(theme string) (string, error) {
	var row Plugins
	err := dbconnect.Connect().Where("theme = ?", theme).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "{}", nil
	}
	return row.Data, err
}

type Update struct {
	Plugins  *Plugins
	Profile  *Profile
	Remove   string
	Releases []Release
}

func (u Update) Save(expected uint64, catalog string) error {
	return dbconnect.Connect().Transaction(func(db *gorm.DB) error {
		if err := advance(db, expected, catalog); err != nil {
			return err
		}
		if u.Remove != "" {
			return db.Where("digest = ?", u.Remove).Delete(&Profile{}).Error
		}
		if u.Plugins != nil {
			if err := db.Clauses(clause.OnConflict{UpdateAll: true}).Create(u.Plugins).Error; err != nil {
				return err
			}
		}
		if u.Profile != nil {
			if err := db.Clauses(clause.OnConflict{UpdateAll: true}).Create(u.Profile).Error; err != nil {
				return err
			}
		}
		if len(u.Releases) == 0 {
			return nil
		}
		// The catalog CAS serializes writers. Replace the two retained snapshots together.
		if err := db.Where("revision >= ?", 0).Delete(&Release{}).Error; err != nil {
			return err
		}
		return db.Create(&u.Releases).Error
	})
}
func advance(db *gorm.DB, expected uint64, catalog string) error {
	row := Entity{ID: 1, Generation: expected + 1, Catalog: catalog}
	var result *gorm.DB
	if expected == 0 {
		result = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	} else {
		result = db.Model(&Entity{}).Where("id = ? AND generation = ?", 1, expected).Updates(map[string]any{"generation": row.Generation, "catalog": catalog})
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrConflict
	}
	return nil
}
