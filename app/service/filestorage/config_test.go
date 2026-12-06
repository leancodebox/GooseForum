package filestorage

import (
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func TestInitialStorageDefaultsAndInvalidDriver(t *testing.T) {
	setupProfiles(t)
	setStoragePreference(t, "storage.driver", "unknown")
	if err := Initialize(t.Context()); err == nil {
		t.Fatal("unknown driver accepted")
	}
	setStoragePreference(t, "storage.driver", "database")
	if err := Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}
	view, err := StorageOverview(t.Context())
	if err != nil || view.ImageConnectionID != "database" || view.AttachmentConnectionID != "database" {
		t.Fatalf("database defaults: %v", err)
	}
}

func setStoragePreference(t *testing.T, key string, value any) {
	t.Helper()
	old := preferences.GetString(key)
	preferences.Set(key, value)
	t.Cleanup(func() {
		preferences.Set(key, old)
		_ = Configure(NewDatabaseStore())
	})
}
