package sqlconnect

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"

	"github.com/glebarez/sqlite"
	"github.com/leancodebox/GooseForum/app/bundles/logging"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var debug = setting.IsDebug()

type Config struct {
	Connection         string
	DbUrl              string
	DbPath             string
	MaxIdleConnections int
	MaxOpenConnections int
	MaxLifeSeconds     int
	PrepareStmt        bool
	PrepareStmtMaxSize int
	PrepareStmtTTL     int // 秒，0 表示不设置 TTL
}

type Connect struct {
	Config  Config
	Connect *gorm.DB
	Error   error
	Init    bool
}

func TestConfig() Config {
	return Config{
		Connection:         "sqlite",
		DbPath:             ":memory:",
		MaxIdleConnections: 1,
		MaxOpenConnections: 1,
		MaxLifeSeconds:     60,
		PrepareStmt:        true,
		PrepareStmtMaxSize: 256,
		PrepareStmtTTL:     900,
	}
}

func (itself *Connect) IsSqlite() bool {
	return strings.EqualFold(strings.TrimSpace(itself.Config.Connection), "sqlite")
}

func GetConnectByPreferences(preferences preferences.ExclusivePreferences) Connect {
	c := Config{
		Connection:         preferences.Get(`connection`, `sqlite`),
		DbUrl:              preferences.Get(`url`),
		DbPath:             preferences.Get(`path`, `:memory:`),
		MaxIdleConnections: preferences.GetInt(`maxIdleConnections`, 2),
		MaxOpenConnections: preferences.GetInt(`maxOpenConnections`, 2),
		MaxLifeSeconds:     preferences.GetInt(`maxLifeSeconds`, 60),
		PrepareStmt:        preferences.GetBool(`PrepareStmt`, true),
		PrepareStmtMaxSize: preferences.GetInt(`PrepareStmtMaxSize`, 256),
		PrepareStmtTTL:     preferences.GetInt(`PrepareStmtTTL`, 900),
	}
	return GetConnect(c)
}

// buildGormConfig 统一构造 GORM 配置，避免三处重复
func buildGormConfig(c Config) *gorm.Config {
	return &gorm.Config{
		Logger:             logging.NewGormLoggerWithDefault(),
		PrepareStmt:        c.PrepareStmt,
		PrepareStmtMaxSize: c.PrepareStmtMaxSize,
		PrepareStmtTTL:     time.Duration(c.PrepareStmtTTL) * time.Second,
	}
}

// GetConnect 初始化模型
func GetConnect(config Config) Connect {
	var dbIns *gorm.DB
	var err error

	switch strings.ToLower(strings.TrimSpace(config.Connection)) {
	case "sqlite":
		slog.Info("use sqlite")
		dbIns, err = connectSqlLiteDB(config)
	case "mysql":
		slog.Info("use mysql")
		dbIns, err = connectMysqlDB(config)
	case "postgres", "postgresql":
		slog.Info("use postgresql")
		dbIns, err = connectPostgresDB(config)
	default:
		slog.Info("use sqlite because unselect db")
		dbIns, err = connectSqlLiteDB(config)
	}

	if err != nil {
		slog.Error(err.Error())
		return Connect{Config: config, Connect: dbIns, Error: err}
	}

	if debug {
		slog.Info("开启debug")
		dbIns = dbIns.Debug()
	}

	sqlDB, err := dbIns.DB()
	if err != nil {
		slog.Error(err.Error())
		return Connect{Config: config, Connect: dbIns, Error: err}
	}

	sqlDB.SetMaxOpenConns(config.MaxOpenConnections)
	sqlDB.SetMaxIdleConns(config.MaxIdleConnections)
	sqlDB.SetConnMaxLifetime(time.Duration(config.MaxLifeSeconds) * time.Second)

	return Connect{Config: config, Connect: dbIns, Error: err}
}

func connectMysqlDB(config Config) (*gorm.DB, error) {
	gormConfig := mysql.New(mysql.Config{
		DSN: config.DbUrl,
	})
	return gorm.Open(gormConfig, buildGormConfig(config))
}

func connectPostgresDB(config Config) (*gorm.DB, error) {
	return gorm.Open(postgresDialector(config.DbUrl), buildGormConfig(config))
}

func postgresDialector(dbUrl string) gorm.Dialector {
	return postgres.Open(dbUrl)
}

func connectSqlLiteDB(config Config) (*gorm.DB, error) {
	dbPath := config.DbPath
	if dbPath == "" {
		dbPath = ":memory:"
	} else if dbPath == ":memory:" {
		// ":memory:"
	} else if err := createFileIfNotExists(dbPath); err != nil {
		return nil, err
	}

	dsn := buildSQLiteDSN(dbPath, map[string]string{
		"journal_mode":       "WAL",
		"cache_size":         "-20000",
		"synchronous":        "NORMAL",
		"journal_size_limit": "1048576",
		"wal_autocheckpoint": "1000",
		"page_size":          "8192",
		"busy_timeout":       "5000",
		"foreign_keys":       "1", // SQLite 默认不强制外键，显式打开
	})

	return gorm.Open(sqlite.Open(dsn), buildGormConfig(config))
}

func createFileIfNotExists(filePath string) error {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(filePath), 0750); err != nil {
			return err
		}
		if err := os.WriteFile(filePath, []byte(""), 0600); err != nil {
			return err
		}
	}
	return nil
}

func buildSQLiteDSN(filepath string, config map[string]string) string {
	basePath := filepath
	existingParams := make(map[string]string)
	if before, after, ok := strings.Cut(filepath, "?"); ok {
		basePath = before
		for param := range strings.SplitSeq(after, "&") {
			if after, ok := strings.CutPrefix(param, "_pragma="); ok {
				if pidx := strings.Index(after, "("); pidx != -1 {
					key := after[:pidx]
					value := after[pidx+1 : len(after)-1]
					existingParams[key] = value
				}
			}
		}
	}

	var params []string
	for key, value := range config {
		if _, exists := existingParams[key]; exists {
			continue
		}
		params = append(params, fmt.Sprintf("_pragma=%s(%s)", key, value))
	}
	for key, value := range existingParams {
		params = append(params, fmt.Sprintf("_pragma=%s(%s)", key, value))
	}

	if len(params) > 0 {
		return basePath + "?" + strings.Join(params, "&")
	}
	return basePath
}