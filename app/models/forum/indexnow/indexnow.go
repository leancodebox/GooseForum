package indexnow

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sync"

	"gorm.io/gorm"
)

type IndexNowConfig struct {
	ID       uint   `gorm:"primaryKey;check:id = 1"`
	KeyValue string `gorm:"column:key_value;not null"`
}

func (IndexNowConfig) TableName() string {
	return "indexnow_config"
}

var (
	indexNowKeyMu    sync.RWMutex
	indexNowKeyCache string
	indexNowInitOnce sync.Once
	indexNowInitErr  error
)

// InitIndexNowKey 启动时调用，确保数据库中有 Key。
// 重复调用是安全的，只会执行一次初始化逻辑。
func InitIndexNowKey(db *gorm.DB) error {
	indexNowInitOnce.Do(func() {
		indexNowInitErr = initIndexNowKey(db)
	})
	return indexNowInitErr
}

func initIndexNowKey(db *gorm.DB) error {
	var cfg IndexNowConfig
	err := db.First(&cfg, 1).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		newKey := rand.Text()
		cfg = IndexNowConfig{
			ID:       1,
			KeyValue: newKey,
		}
		if err := db.Create(&cfg).Error; err != nil {
			return fmt.Errorf("create indexnow key: %w", err)
		}
		setIndexNowKey(newKey)
		return nil
	}
	if err != nil {
		return fmt.Errorf("load indexnow key: %w", err)
	}

	setIndexNowKey(cfg.KeyValue)
	return nil
}

func setIndexNowKey(key string) {
	indexNowKeyMu.Lock()
	indexNowKeyCache = key
	indexNowKeyMu.Unlock()
}

// GetIndexNowKey 供路由和提交逻辑调用。
func GetIndexNowKey() string {
	indexNowKeyMu.RLock()
	defer indexNowKeyMu.RUnlock()
	return indexNowKeyCache
}