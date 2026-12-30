package pageConfig

import (
	"errors"

	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"gorm.io/gorm"
)

func SecuritySettingsForPolicy(defaults SecurityAndRegistration) (SecurityAndRegistration, error) {
	return SecuritySettingsIn(builder(), defaults)
}

func SecuritySettingsIn(tx *gorm.DB, defaults SecurityAndRegistration) (SecurityAndRegistration, error) {
	var row struct{ Config string }
	err := tx.Model(&Entity{}).Where("page_type = ?", SecuritySettings).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return defaults, nil
	}
	if err != nil {
		return SecurityAndRegistration{}, err
	}
	return DecodeSecuritySettings(row.Config, defaults)
}

func SaveSecuritySettingsForPolicy(tx *gorm.DB, settings SecurityAndRegistration) error {
	var row struct{ Id uint64 }
	err := tx.Model(&Entity{}).Where("page_type = ?", SecuritySettings).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tx.Create(&Entity{PageType: SecuritySettings, Config: jsonopt.Encode(settings)}).Error
	}
	if err != nil {
		return err
	}
	return tx.Model(&Entity{}).Where("id = ?", row.Id).Update("config", jsonopt.Encode(settings)).Error
}
