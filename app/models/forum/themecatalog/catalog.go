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

func Save(expected uint64, catalog string) error {
	db := dbconnect.Connect()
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
