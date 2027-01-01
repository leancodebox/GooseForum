//go:build darwin || linux

package console

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
	"gorm.io/gorm"
)

// Send a real signal in an isolated server process after the storage listener
// has started and while the public-page listener is loading its initial snapshot.
func TestSIGTERMDuringBroadcastStartup(t *testing.T) {
	const child = "GOOSEFORUM_TEST_STARTUP_SIGNAL_CHILD"
	if os.Getenv(child) != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSIGTERMDuringBroadcastStartup$", "-test.v")
		cmd.Env = append(os.Environ(), child+"=1")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("startup SIGTERM: %v\n%s", err, output)
		}
		return
	}
	preferences.Set("db.migration", "off")
	preferences.Set("storage.driver", "database")
	preferences.Set("cache.driver", "memory")
	if addr := os.Getenv("GOOSEFORUM_TEST_REDIS_URL"); addr != "" {
		preferences.Set("cache.driver", "redis")
		preferences.Set("cache.redis.url", addr)
		preferences.Set("cache.redis.prefix", "test-startup-signal")
	}
	if err := storageprofile.DB().AutoMigrate(&storageprofile.Settings{}, &storageprofile.Connection{}, &filedata.Entity{}); err != nil {
		t.Fatal(err)
	}
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}, &themecatalog.Entity{}); err != nil {
		t.Fatal(err)
	}
	r, err := newServeRuntime("0")
	if err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	if err = db.Callback().Query().Before("gorm:query").Register("test:signal_during_page_load", func(tx *gorm.DB) {
		if tx.Statement.Table != "page_config" {
			return
		}
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			exited <- err
			return
		}
		<-tx.Statement.Context.Done()
		// Cancellation alone is insufficient: wait() must also join this goroutine.
		time.Sleep(25 * time.Millisecond)
		exited <- tx.Statement.Context.Err()
	}); err != nil {
		t.Fatal(err)
	}
	r.start()
	r.wait()
	select {
	case err := <-exited:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("initial load ended with %v", err)
		}
	default:
		t.Fatal("shutdown returned before initial load exited")
	}
	rec := httptest.NewRecorder()
	adaptor.FiberApp(r.server)(rec, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("startup gate opened during shutdown: %d", rec.Code)
	}
	closer.CloseAll()
}
