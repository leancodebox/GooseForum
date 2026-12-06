package attachmentservice

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/defaultconfig"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	"github.com/leancodebox/GooseForum/app/models/forum/attachments"
	f "github.com/leancodebox/GooseForum/app/service/filestorage"
)

// Run against a disposable private bucket or mount. The test creates and deletes
// its own generated objects and keeps forum metadata in the in-memory test DB.
func TestRemoteAttachmentLifecycle(t *testing.T) {
	driver := os.Getenv("GF_TEST_STORAGE_DRIVER")
	if driver == "" {
		t.Skip("external storage fixture not configured")
	}
	ctx := context.Background()
	if err := dbconnect.Connect().AutoMigrate(&attachments.Entity{}); err != nil {
		t.Fatal(err)
	}
	if err := p.DB().AutoMigrate(&p.Settings{}, &p.Connection{}, &filedata.Entity{}); err != nil {
		t.Fatal(err)
	}
	previous := preferences.SecretKey()
	preferences.Set("app.secretKey", base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
	t.Cleanup(func() { preferences.Set("app.secretKey", previous); f.Configure(f.NewDatabaseStore()) })
	if err := f.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	settings, err := f.StorageOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := os.Getenv("GF_TEST_STORAGE_ENDPOINT")
	target := os.Getenv("GF_TEST_STORAGE_TARGET")
	secret := os.Getenv("GF_TEST_STORAGE_PASSWORD")
	user := os.Getenv("GF_TEST_STORAGE_USER")
	loc := p.Location{Endpoint: endpoint, Bucket: target, PathStyle: true, Region: "us-east-1"}
	creds := f.Credentials{AccessKey: user, SecretKey: secret}
	if driver == "openlist" {
		loc = p.Location{BaseURL: endpoint, Dir: target}
		creds = f.Credentials{Username: user, Password: secret}
	}
	id, err := f.SaveConnection(ctx, "", f.ConnectionInput{Name: "Integration", Driver: driver, Purpose: "attachment", Revision: settings.Revision, Location: &loc, Credentials: creds})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.TestConnection(ctx, id); err != nil {
		t.Fatal(err)
	}
	settings.Revision++
	settings.AttachmentConnectionID = id
	if err = f.SelectConnections(ctx, settings.Settings); err != nil {
		t.Fatal(err)
	}
	uploader := Uploader{userID: 42, config: defaultconfig.GetDefaultPostingSettingsConfig().Attachments}
	item, err := uploader.Upload(ctx, "private.txt", strings.NewReader("private content"))
	if err != nil {
		t.Fatal(err)
	}
	settings.Revision++
	settings.AttachmentConnectionID = p.Database
	if err = f.SelectConnections(ctx, settings.Settings); err != nil {
		t.Fatal(err)
	}
	for _, user := range []uint64{0, 43} {
		if _, _, err = Open(ctx, user, item.ID); err == nil {
			t.Fatalf("unauthorized download for %d", user)
		}
	}
	_, obj, err := Open(ctx, 42, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(obj.Body)
	obj.Body.Close()
	if err != nil || string(data) != "private content" {
		t.Fatalf("read: %v", err)
	}
	if err = Cancel(ctx, 42, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = attachments.Get(item.ID); err == nil {
		t.Fatal("canceled attachment still exists")
	}
}
