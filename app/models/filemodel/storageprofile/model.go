package storageprofile

import (
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/db4fileconnect"
	"gorm.io/gorm"
)

const Database = "database"
const Legacy = "legacy-s3"

type Location struct {
	Endpoint    string `json:"endpoint,omitempty"`
	Bucket      string `json:"bucket,omitempty"`
	Region      string `json:"region,omitempty"`
	Secure      bool   `json:"secure"`
	PathStyle   bool   `json:"pathStyle"`
	PublicURL   string `json:"publicUrl,omitempty"`
	BaseURL     string `json:"baseUrl,omitempty"`
	Dir         string `json:"dir,omitempty"`
	ProxyUpload bool   `json:"proxyUpload,omitempty"`
}

type Connection struct {
	ID          string    `gorm:"primaryKey;size:36" json:"id"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	Driver      string    `gorm:"size:16;not null" json:"driver"`
	Purpose     string    `gorm:"size:16;not null" json:"purpose"`
	Location    Location  `gorm:"column:settings_json;serializer:json;type:text" json:"location"`
	Credentials string    `gorm:"column:credentials_ciphertext;type:text" json:"-"`
	Archived    bool      `gorm:"not null;default:false" json:"archived"`
	CreatedAt   time.Time `json:"-"`
	UpdatedAt   time.Time `json:"-"`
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
