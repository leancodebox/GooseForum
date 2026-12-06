package filestorage

import (
	"strings"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
)

// Legacy TOML is read only while claiming a new storage settings row.
func legacyImageConnection() (string, p.Connection, Credentials) {
	driver := strings.ToLower(strings.TrimSpace(preferences.GetString("storage.driver", p.Database)))
	location := p.Location{
		Endpoint:  preferences.GetString("storage.s3.endpoint"),
		Bucket:    preferences.GetString("storage.s3.bucket"),
		PublicURL: preferences.GetString("storage.s3.publicUrl"),
		Region:    preferences.GetString("storage.s3.region"),
		Secure:    preferences.GetBool("storage.s3.secure", true),
		PathStyle: preferences.GetBool("storage.s3.pathStyle", false),
	}
	credentials := Credentials{
		AccessKey:    preferences.GetString("storage.s3.accessKey"),
		SecretKey:    preferences.GetString("storage.s3.secretKey"),
		SessionToken: preferences.GetString("storage.s3.sessionToken"),
	}
	return driver, p.Connection{ID: p.Legacy, Name: "Legacy S3", Driver: S3Driver, Purpose: "image", Location: location}, credentials
}
