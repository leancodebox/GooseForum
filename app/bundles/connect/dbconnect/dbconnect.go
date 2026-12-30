package dbconnect

import (
	"errors"
	"sync"

	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/connect/sqlconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"

	"gorm.io/gorm"
)

// IsDuplicateKey classifies a failed insert without changing error handling on other queries.
func IsDuplicateKey(db *gorm.DB, err error) bool {
	if err == nil {
		return false
	}
	if translator, ok := db.Dialector.(gorm.ErrorTranslator); ok {
		err = translator.Translate(err)
	}
	return errors.Is(err, gorm.ErrDuplicatedKey)
}

var (
	once = new(sync.Once)
)

var dbConnect sqlconnect.Connect

func Connect() *gorm.DB {
	once.Do(func() {
		if preferences.IsTestMode() {
			dbConnect = sqlconnect.GetConnect(sqlconnect.TestConfig())
		} else {
			dbConfig := preferences.GetExclusivePreferences("db.default")
			dbConnect = sqlconnect.GetConnectByPreferences(dbConfig)
		}
		// 注册到全局关闭管理器
		closer.RegisterPriority(closer.PriorityDatabase, func() error {
			dbConnect.Close()
			return nil
		})
	})
	return dbConnect.Connect
}

func IsSqlite() bool {
	Connect()
	return dbConnect.IsSqlite()
}

// Close 关闭数据库连接
func Close() {
	dbConnect.Close()
}

func BackupSQLiteHandle() {
	dbConnect.BackupSQLiteHandle()
}
