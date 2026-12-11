package sitebundle

import (
	"archive/zip"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/themecatalog"
)

func TestRollbackFromFallback(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&themecatalog.Entity{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&themecatalog.Entity{}, 1) })
	m := Manager{dir: t.TempDir()}
	m.live.Store(&snapshot{Catalog: Catalog{Active: "missing", Previous: Builtin, Fallback: true}})
	c, err := m.Change(0, "rollback", Builtin, nil)
	if err != nil || c.Fallback || c.Previous != "" || c.Active != Builtin {
		t.Fatalf("rollback retained broken release: %+v %v", c, err)
	}
	if err := m.load(""); err != nil || m.Overview().Previous != "" {
		t.Fatalf("reload after rollback: %+v %v", m.Overview(), err)
	}
}

func TestLoad(t *testing.T) {
	const manifest = `{"format":1,"pageMajor":1,"name":"Plain","id":"plain","version":"1.0.0","entry":"assets/main.js"}`
	makeZip := func(names ...string) string {
		t.Helper()
		filename := filepath.Join(t.TempDir(), "theme.zip")
		file, err := os.Create(filename)
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(file)
		for _, name := range append([]string{"theme.json"}, names...) {
			entry, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			content := "export default 1"
			if name == "theme.json" {
				content = manifest
			}
			if _, err = entry.Write([]byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		if err = file.Close(); err != nil {
			t.Fatal(err)
		}
		return filename
	}
	m := Manager{dir: t.TempDir()}
	s := &snapshot{}
	install := func(filename string) (*Bundle, error) {
		file, err := os.Open(filename)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		return m.install(s, file)
	}
	for _, names := range [][]string{nil, {"assets/main.js", "../escape.js"}, {"assets/main.js", "assets/main.js"}, {"assets/main.js", "assets/../other.js"}} {
		if _, err := install(makeZip(names...)); err == nil {
			t.Fatalf("accepted %v", names)
		}
	}
	if files, err := os.ReadDir(m.dir); err != nil || len(files) != 0 {
		t.Fatalf("invalid install left files: %v %v", files, err)
	}
	zipPath := makeZip("assets/main.js", "assets/nested/lazy.js")
	b, err := install(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(m.dir); err != nil || len(files) != 1 || !files[0].IsDir() || files[0].Name() != b.Digest {
		t.Fatalf("installed files: %v %v", files, err)
	}
	if _, err = install(zipPath); err != nil || len(s.Packages) != 1 {
		t.Fatalf("duplicate install: %v", err)
	}
	legacy := Manager{dir: t.TempDir()}
	oldZip := filepath.Join(legacy.dir, b.Digest+".zip")
	if err = os.Rename(zipPath, oldZip); err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.open(s.Catalog, b.Digest); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(oldZip); err != nil {
		t.Fatal(err)
	}
	b, err = legacy.open(s.Catalog, b.Digest)
	if err != nil {
		t.Fatal(err)
	}
	for url, status := range map[string]int{b.Prefix + "assets/main.js": 200, b.Prefix + "assets/nested/lazy.js": 200, b.Prefix + "assets/../theme.json": 404, b.Prefix + "theme.json": 404, "/site-assets/wrong/assets/main.js": 404} {
		response := httptest.NewRecorder()
		b.ServeHTTP(response, httptest.NewRequest("GET", url, nil))
		if response.Code != status {
			t.Fatalf("%s: %d", url, response.Code)
		}
	}
	if err = os.Remove(filepath.Join(b.dir, "assets", "main.js")); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	b.ServeHTTP(response, httptest.NewRequest("GET", b.Prefix+"assets/main.js", nil))
	if response.Code != 404 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing asset: %d", response.Code)
	}
}
