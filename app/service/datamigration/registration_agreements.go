package datamigration

import (
	"encoding/json"
	"errors"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MoveRegistrationAgreements keeps an existing standalone configuration on retry.
func MoveRegistrationAgreements(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var site pageConfig.Entity
		err := tx.Where("page_type = ?", pageConfig.SiteSettings).First(&site).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(site.Config), &fields); err != nil {
			return err
		}
		raw, ok := fields["agreements"]
		if !ok {
			return nil
		}
		destination := pageConfig.Entity{PageType: pageConfig.RegistrationAgreements, Config: string(raw)}
		created := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "page_type"}}, DoNothing: true}).Create(&destination)
		if created.Error != nil {
			return created.Error
		}
		if created.RowsAffected == 0 {
			if err := mergeLegacyAgreements(tx, raw); err != nil {
				return err
			}
		}
		delete(fields, "agreements")
		updated, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		result := tx.Model(&site).Where("config = ?", site.Config).Update("config", string(updated))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("site settings changed during registration agreement migration")
		}
		return nil
	})
}

// Keep already-saved documents authoritative, including intentionally empty translations.
func mergeLegacyAgreements(tx *gorm.DB, raw json.RawMessage) error {
	var row pageConfig.Entity
	if err := tx.Where("page_type = ?", pageConfig.RegistrationAgreements).First(&row).Error; err != nil {
		return err
	}
	type translations map[string]map[string]json.RawMessage
	var previous, current translations
	if err := json.Unmarshal(raw, &previous); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(row.Config), &current); err != nil {
		return err
	}
	if current == nil {
		current = make(translations)
	}
	changed := false
	for locale, pair := range previous {
		for kind, doc := range pair {
			if _, ok := current[locale][kind]; ok {
				continue
			}
			if current[locale] == nil {
				current[locale] = make(map[string]json.RawMessage)
			}
			current[locale][kind] = doc
			changed = true
		}
	}
	if !changed {
		return nil
	}
	merged, err := json.Marshal(current)
	if err != nil {
		return err
	}
	result := tx.Model(&row).Where("config = ?", row.Config).Update("config", string(merged))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("registration agreements changed during migration")
	}
	return nil
}
