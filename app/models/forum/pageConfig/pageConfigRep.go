package pageConfig

import (
	"context"
	"errors"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
	"github.com/leancodebox/GooseForum/app/bundles/queryopt"
	"github.com/spf13/cast"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func create(entity *Entity) int64 {
	result := builder().Create(entity)
	return result.RowsAffected
}

func save(entity *Entity) int64 {
	result := builder().Save(entity)
	return result.RowsAffected
}

func CreateOrSave(entity *Entity) int64 {
	if entity.Id == 0 {
		return create(entity)
	}

	return save(entity)
}

// SaveConfig stores one typed page configuration and reports persistence
// errors to callers that need transactional configuration reloads.
func SaveConfig(pageType string, config string) error {
	entity := GetByPageType(pageType)
	entity.PageType = pageType
	entity.Config = config
	if entity.Id == 0 {
		return builder().Create(&entity).Error
	}
	return builder().Save(&entity).Error
}

// SaveSiteConfig preserves avatar settings omitted by older clients. Compare-and-swap
// also protects a concurrent pool change between reading and writing the site settings.
func SaveSiteConfig(settings SiteSettingsConfig) error {
	return saveMergedConfig(SiteSettings, jsonopt.Encode(settings), func(raw string) (string, error) {
		next := settings
		if next.SiteIcon == nil || next.AvatarPool == nil || next.DefaultLocale == "" || next.MaxConcurrentEventPolls == 0 {
			previous, err := jsonopt.DecodeE[SiteSettingsConfig](raw)
			if err != nil {
				return "", err
			}
			// Older admin clients send only the logo URL when saving unrelated settings.
			if next.SiteIcon == nil && next.SiteLogo == previous.SiteLogo {
				next.SiteIcon = previous.SiteIcon
			}
			if next.MaxConcurrentEventPolls == 0 {
				next.MaxConcurrentEventPolls = previous.MaxConcurrentEventPolls
			}
			if next.DefaultLocale == "" {
				next.DefaultLocale = previous.DefaultLocale
			}
			if next.AvatarPool == nil && previous.AvatarPool != nil {
				next.AvatarPool = previous.AvatarPool
				next.DisableDefaultAvatar = previous.DisableDefaultAvatar
				next.DefaultAvatarFile = ""
			}
		}
		return jsonopt.Encode(next), nil
	})
}

// SavePostingConfig preserves the current author permission when a legacy client omits it.
func SavePostingConfig(settings PostingContent, allowAuthorClose *bool) error {
	if allowAuthorClose != nil {
		settings.Discussion.AllowAuthorClose = *allowAuthorClose
	}
	encoded := jsonopt.Encode(settings)
	return saveMergedConfig(PostingSettings, encoded, func(raw string) (string, error) {
		if allowAuthorClose != nil {
			return encoded, nil
		}
		previous, err := jsonopt.DecodeE[PostingContent](raw)
		if err != nil {
			return "", err
		}
		settings.Discussion = previous.Discussion
		return jsonopt.Encode(settings), nil
	})
}

func saveMergedConfig(pageType, initial string, merge func(string) (string, error)) error {
	return updateConfig(pageType, func(row Entity) (string, error) {
		if row.Id == 0 {
			return initial, nil
		}
		return merge(row.Config)
	})
}

// OAuth updates merge omitted secrets against the persisted row and retry if a
// different instance rotates a credential during validation.
func UpdateOAuthConfig(prepare func(OAuthSettingsConfig) (OAuthSettingsConfig, error)) error {
	return updateConfig(OAuthSettings, func(row Entity) (string, error) {
		var current OAuthSettingsConfig
		if row.Id != 0 {
			var err error
			current, err = jsonopt.DecodeE[OAuthSettingsConfig](row.Config)
			if err != nil {
				return "", err
			}
		}
		next, err := prepare(current)
		if err != nil {
			return "", err
		}
		return jsonopt.EncodeE(next)
	})
}

// EditConfig retries the edit against the latest persisted value on conflict.
// Returning false from edit leaves the row untouched.
func EditConfig[T any](pageType string, initial T, edit func(*T) bool) (T, bool, error) {
	var result T
	unchanged := errors.New("configuration unchanged")
	err := updateConfig(pageType, func(row Entity) (string, error) {
		result = initial
		if row.Id != 0 {
			current, err := jsonopt.DecodeE[T](row.Config)
			if err != nil {
				return "", err
			}
			result = current
		}
		if !edit(&result) {
			return "", unchanged
		}
		return jsonopt.EncodeE(result)
	})
	if errors.Is(err, unchanged) {
		return result, false, nil
	}
	return result, err == nil, err
}

func updateConfig(pageType string, prepare func(Entity) (string, error)) error {
	for range 3 {
		var row Entity
		err := builder().Where("page_type = ?", pageType).First(&row).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		next, err := prepare(row)
		if err != nil {
			return err
		}
		if row.Id == 0 {
			row = Entity{PageType: pageType, Config: next}
			result := builder().Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
			if result.Error != nil || result.RowsAffected == 1 {
				return result.Error
			}
			continue
		}
		saved, err := CompareAndSwapConfig(row, next)
		if err != nil || saved {
			return err
		}
	}
	return errors.New("settings changed concurrently")
}

// CompareAndSwapConfig updates one configuration only when it has not changed
// since the caller read it. This prevents runtime status updates from
// overwriting concurrent administrator changes.
func CompareAndSwapConfig(entity Entity, config string) (bool, error) {
	if entity.Id == 0 {
		return false, nil
	}
	query := builder().Where("id = ? AND config = ?", entity.Id, entity.Config)
	if _, offset := entity.UpdatedAt.Zone(); query.Dialector.Name() == "sqlite" && offset == 0 {
		// SQLite CURRENT_TIMESTAMP stores UTC without the offset added by the Go driver.
		legacy := entity.UpdatedAt.Format("2006-01-02 15:04:05.999999999")
		query = query.Where("(updated_at = ? OR updated_at = ?)", entity.UpdatedAt, legacy)
	} else {
		query = query.Where("updated_at = ?", entity.UpdatedAt)
	}
	result := query.Updates(map[string]any{"config": config, "updated_at": time.Now()})
	return result.RowsAffected == 1, result.Error
}

func GetByPageType(pageType string) (entity Entity) {
	builder().Where(queryopt.Eq(filedPageType, pageType)).First(&entity)
	return
}

func GetConfigByPageType[T any](pageType string, defaultValue T) T {
	var entity Entity
	builder().Where(queryopt.Eq(filedPageType, pageType)).First(&entity)
	if entity.Id > 0 {
		return jsonopt.Decode[T](entity.Config)
	}

	return defaultValue
}

const AppMigrationVersion uint32 = 35

func GetMigrationVersion() uint32 {
	configEntity := GetByPageType(Migration)
	return cast.ToUint32(configEntity.Config)
}

func SyncMigrationVersion(version uint32) error {
	configEntity := GetByPageType(Migration)
	configEntity.PageType = Migration
	configEntity.Config = cast.ToString(version)
	if configEntity.Id == 0 {
		return builder().Create(&configEntity).Error
	}
	return builder().Save(&configEntity).Error
}

func GetMigrationVersionWithDB(conn *gorm.DB) (uint32, error) {
	var entity Entity
	err := conn.Where("page_type = ?", Migration).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return cast.ToUint32(entity.Config), err
}

func SyncMigrationVersionWithDB(conn *gorm.DB, version uint32) error {
	entity := Entity{PageType: Migration, Config: cast.ToString(version)}
	return conn.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "page_type"}},
		DoUpdates: clause.AssignmentColumns([]string{"config", "updated_at"}),
	}).Create(&entity).Error
}

func SnapshotRows(ctx context.Context) ([]Entity, error) {
	var rows []Entity
	err := builder().WithContext(ctx).Select("page_type", "config").
		Where("page_type NOT IN ?", []string{Migration, Version, TrustSettingsBeforeSharedCooldown}).
		Find(&rows).Error
	return rows, err
}
