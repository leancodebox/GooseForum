package storageprofile

import (
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/db4fileconnect"
	"gorm.io/gorm"
)

const Database = "database"
const Legacy = "legacy-s3"

type UploadMode string

const (
	UploadProxy  UploadMode = "proxy"
	UploadDirect UploadMode = "direct"
)

type Location struct {
	Endpoint  string `json:"endpoint,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	Region    string `json:"region,omitempty"`
	Secure    bool   `json:"secure"`
	PathStyle bool   `json:"pathStyle"`
	PublicURL string `json:"publicUrl,omitempty"`
	BaseURL   string `json:"baseUrl,omitempty"`
	Dir       string `json:"dir,omitempty"`
	// Compatibility with connections written before upload_mode was added.
	ProxyUpload bool `json:"proxyUpload,omitempty"`
}

type Connection struct {
	ID          string     `gorm:"primaryKey;size:36" json:"id"`
	Name        string     `gorm:"size:128;not null" json:"name"`
	Driver      string     `gorm:"size:16;not null" json:"driver"`
	Purpose     string     `gorm:"size:16;not null" json:"purpose"`
	UploadMode  UploadMode `gorm:"size:16;not null;default:''" json:"uploadMode,omitempty"`
	Location    Location   `gorm:"column:settings_json;serializer:json;type:text" json:"location"`
	Credentials string     `gorm:"column:credentials_ciphertext;type:text" json:"-"`
	Archived    bool       `gorm:"not null;default:false" json:"archived"`
	CreatedAt   time.Time  `json:"-"`
	UpdatedAt   time.Time  `json:"-"`
}

// EffectiveUploadMode preserves the historical S3 default for unmodified rows and TOML imports.
func (c Connection) EffectiveUploadMode() UploadMode {
	if c.Driver != "s3" || c.Purpose != "image" {
		return UploadProxy
	}
	if c.UploadMode != "" {
		return c.UploadMode
	}
	if c.Location.ProxyUpload {
		return UploadProxy
	}
	return UploadDirect
}

func (Connection) TableName() string { return "storage_connections" }

type Settings struct {
	ID                     int    `gorm:"primaryKey;autoIncrement:false" json:"-"`
	ImageConnectionID      string `gorm:"size:36;default:database;not null" json:"imageConnectionId"`
	AttachmentConnectionID string `gorm:"size:36;default:database;not null" json:"attachmentConnectionId"`
	Revision               uint64 `gorm:"not null;default:1" json:"revision"`
}

func (Settings) TableName() string { return "storage_settings" }
func DB() *gorm.DB                 { return db4fileconnect.Connect() }
func ResolveID(driver, id string) string {
	if id != "" {
		return id
	}
	if driver == "s3" {
		return Legacy
	}
	return driver
}
