package filestorage

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
)

func setupProfiles(t *testing.T) {
	t.Helper()
	setupDatabaseStoreTest(t)
	clientCache.Lock()
	clear(clientCache.entries)
	clientCache.Unlock()
	db := p.DB()
	if err := db.AutoMigrate(&p.Connection{}, &p.Settings{}); err != nil {
		t.Fatal(err)
	}
	for _, model := range []any{&p.Connection{}, &p.Settings{}} {
		if err := db.Where("1=1").Delete(model).Error; err != nil {
			t.Fatal(err)
		}
	}
	setStoragePreference(t, "app.secretKey", base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
}

func TestS3ImageProxyUpload(t *testing.T) {
	setupProfiles(t)
	for k, v := range map[string]any{"driver": "s3", "s3.endpoint": "https://s3.example.com", "s3.bucket": "test-images", "s3.region": "us-east-1", "s3.accessKey": "test-access", "s3.secretKey": "test-secret"} {
		setStoragePreference(t, "storage."+k, v)
	}
	ctx := context.Background()
	if err := Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if !SupportsDirectUpload() {
		t.Fatal("expected direct uploads by default")
	}
	req := DirectUploadRequest{Name: "proxy.png", ContentType: "image/png", Size: 3, UserId: 1}
	for _, proxy := range []bool{true, false} {
		o, err := StorageOverview(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := SaveConnection(ctx, p.Legacy, ConnectionInput{Revision: o.Revision, ProxyUpload: &proxy}); err != nil {
			t.Fatal(err)
		}
		saved, err := StorageOverview(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(saved.Connections) != 1 || saved.Connections[0].Location.ProxyUpload != proxy || SupportsDirectUpload() == proxy {
			t.Fatalf("proxyUpload=%v not reflected in settings and writer", proxy)
		}
		session, err := BeginDirectUpload(ctx, req)
		if proxy {
			if session != nil || !errors.Is(err, ErrDirectUploadUnsupported) {
				t.Fatalf("proxy mode returned %v, %v", session, err)
			}
		} else if err != nil || session == nil || session.Upload.URL == "" {
			t.Fatalf("direct upload not restored: %v", err)
		}
	}
}

func TestImportedS3RemainsReadableAfterSwitch(t *testing.T) {
	setupProfiles(t)
	// Serve only the old bucket. Requests sent to the new bucket must fail.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/old-bucket/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", "3")
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("ETag", `"1234"`)
		if r.Method == "GET" {
			io.WriteString(w, "old")
		}
	}))
	defer server.Close()
	for k, v := range map[string]any{"driver": "s3", "s3.endpoint": server.URL, "s3.pathStyle": true, "s3.bucket": "old-bucket", "s3.accessKey": "old-access", "s3.secretKey": "sensitive-example", "s3.publicUrl": "https://cdn.example/old", "s3.region": "us-east-1"} {
		setStoragePreference(t, "storage."+k, v)
	}
	ctx := context.Background()
	if _, err := filedata.CreateFileMetadata(ctx, 1, "old.png", "image/png", 3, S3Driver); err != nil {
		t.Fatal(err)
	}
	if _, err := filedata.MarkFileReady(ctx, "old.png"); err != nil {
		t.Fatal(err)
	}
	if err := Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := BeginDirectUpload(ctx, DirectUploadRequest{Name: "pending.png", ContentType: "image/png", Size: 3, UserId: 1}); err != nil {
		t.Fatal(err)
	}
	overview, err := StorageOverview(ctx)
	if err != nil || overview.ImageConnectionID != p.Legacy {
		t.Fatalf("legacy import failed: %v", err)
	}
	raw, _ := json.Marshal(overview)
	if strings.Contains(string(raw), "sensitive-example") {
		t.Fatal("credentials in response")
	}
	loc := overview.Connections[0].Location
	loc.Bucket = "new-bucket"
	loc.PublicURL = "https://cdn.example/new"
	id, err := SaveConnection(ctx, "", ConnectionInput{Revision: 1, Name: "second", UploadMode: new(p.UploadDirect), Driver: "s3", Purpose: "image", Location: &loc, Credentials: Credentials{AccessKey: "new-access", SecretKey: "new-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = SelectConnections(ctx, p.Settings{Revision: 1, ImageConnectionID: id, AttachmentConnectionID: p.Database}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale selection: %v", err)
	}
	if err = SelectConnections(ctx, p.Settings{Revision: 2, ImageConnectionID: id, AttachmentConnectionID: p.Database}); err != nil {
		t.Fatal(err)
	}
	if err = SetArchived(ctx, p.Legacy, 3, true); err != nil {
		t.Fatal(err)
	}
	preferences.Set("storage.driver", "unknown")
	if err = Initialize(ctx); err != nil {
		t.Fatalf("re-read legacy settings: %v", err)
	}
	m, err := CompleteDirectUpload(ctx, CompleteDirectUploadRequest{Name: "pending.png", UserId: 1})
	if err != nil || m.StorageConnectionID != p.Legacy {
		t.Fatalf("complete on old bucket: %v", err)
	}
	o, err := Open(ctx, "old.png")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(o.Body)
	o.Body.Close()
	if err != nil || string(data) != "old" || o.Metadata.GetAccessPath() != "https://cdn.example/old/old.png" {
		t.Fatalf("old image: %q %v", data, err)
	}
	next, err := BeginDirectUpload(ctx, DirectUploadRequest{Name: "next.png", ContentType: "image/png", Size: 3, UserId: 1})
	if err != nil || next.Metadata.StorageConnectionID != id || !strings.Contains(next.Upload.URL, "new-bucket") {
		t.Fatalf("new image target: %v", err)
	}
	page := filedata.FileResourcePage(1, 10)
	for _, item := range page.List {
		if !strings.HasPrefix(item.URL, "https://cdn.example/old/") {
			t.Fatalf("list URL %q", item.URL)
		}
	}
	selection := p.Settings{Revision: 4, ImageConnectionID: p.Legacy, AttachmentConnectionID: p.Database}
	if err = SelectConnections(ctx, selection); err == nil {
		t.Fatal("archived connection selected")
	}
	if err = SetArchived(ctx, p.Legacy, 3, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale restore: %v", err)
	}
	if err = SetArchived(ctx, p.Legacy, 4, false); err != nil {
		t.Fatal(err)
	}
	restored, err := StorageOverview(ctx)
	if err != nil || restored.ImageConnectionID != id || restored.AttachmentConnectionID != p.Database || restored.Revision != 5 {
		t.Fatalf("restoring changed write destinations or unexpected revision: %v", err)
	}
	selection.Revision = restored.Revision
	if err = SelectConnections(ctx, selection); err != nil {
		t.Fatalf("select restored connection: %v", err)
	}
}
func TestOpenListRefreshAndPrivateDownload(t *testing.T) {
	var calls, puts int
	var base string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login":
			calls++
			json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]string{"token": strconv.Itoa(calls)}})
		case "/api/fs/put":
			puts++
			data, _ := io.ReadAll(r.Body)
			if string(data) != "abc" {
				t.Error("upload replay lost body")
			}
			if puts == 1 {
				io.WriteString(w, `{"code":401}`)
			} else {
				io.WriteString(w, `{"code":200}`)
			}
		case "/api/fs/get":
			json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]string{"raw_url": base + "/raw"}})
		case "/raw":
			if r.Header.Get("Authorization") != "" {
				t.Error("raw download leaked authorization")
			}
			http.NotFound(w, r)
		case "/api/fs/remove":
			io.WriteString(w, `{"code":500,"message":"permission denied"}`)
		}
	}))
	defer server.Close()
	base = server.URL
	o, err := newOpenList(p.Location{BaseURL: base, Dir: "/attachments"}, Credentials{Username: "test", Password: "private"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = o.Put(ctx, WriteRequest{Name: "x", Data: []byte("abc"), Size: 3}); err != nil || calls != 2 || puts != 2 {
		t.Fatalf("refresh: %d %d %v", calls, puts, err)
	}
	if _, err = o.Open(ctx, "x"); err == nil {
		t.Fatal("raw download returned 404")
	}
	if err = o.Delete(ctx, "x"); err == nil {
		t.Fatal("ignored removal failure")
	}
}

func TestMissingLegacySettingsCanBeCompletedOnce(t *testing.T) {
	setupProfiles(t)
	ctx := context.Background()
	for k, v := range map[string]string{"driver": "database", "s3.endpoint": "", "s3.bucket": "", "s3.accessKey": "", "s3.secretKey": ""} {
		setStoragePreference(t, "storage."+k, v)
	}
	if _, err := filedata.CreateFileMetadata(ctx, 1, "old.png", "image/png", 3, "s3"); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- Initialize(ctx) }()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	view, err := StorageOverview(ctx)
	if err != nil || view.Revision != 1 || view.ImageConnectionID != p.Database || len(view.Connections) != 1 || view.Connections[0].Configured["accessKey"] {
		t.Fatalf("legacy placeholder: %v", err)
	}
	in := ConnectionInput{Revision: 1, Location: &p.Location{Endpoint: "https://objects.example", Bucket: "restored"}, Credentials: Credentials{AccessKey: "old", SecretKey: "old-secret", SessionToken: "optional"}}
	if _, err = SaveConnection(ctx, p.Legacy, in); err != nil {
		t.Fatal(err)
	}
	in.Revision = 2
	in.Location.Bucket = "different"
	if _, err = SaveConnection(ctx, p.Legacy, in); err == nil {
		t.Fatal("legacy location changed")
	}
	if _, err = SaveConnection(ctx, p.Legacy, ConnectionInput{Revision: 2, ClearSessionToken: true}); err != nil {
		t.Fatal(err)
	}
	var stored p.Connection
	if err = p.DB().First(&stored, "id = ?", p.Legacy).Error; err != nil {
		t.Fatal(err)
	}
	secrets, err := decrypt(stored)
	if err != nil || secrets.SecretKey != "old-secret" || secrets.SessionToken != "" || strings.Contains(stored.Credentials, "old-secret") {
		t.Fatal("secret retention or encryption failed")
	}
}

func TestOpenListCanceledLoginWaiter(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		io.WriteString(w, `{"code":200,"data":{"token":"test"}}`)
	}))
	defer server.Close()
	defer close(release)
	store, err := newOpenList(p.Location{BaseURL: server.URL, Dir: "/private"}, Credentials{Username: "test", Password: "private"})
	if err != nil {
		t.Fatal(err)
	}
	go store.auth(t.Context(), "")
	<-entered
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	done := make(chan error, 1)
	go func() { _, err := store.auth(ctx, ""); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("waiter error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled waiter blocked by in-flight login")
	}
}

func TestPrivateBucketRejectsEquivalentImageEndpoint(t *testing.T) {
	setupProfiles(t)
	setStoragePreference(t, "storage.driver", "database")
	if err := Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}
	loc := p.Location{Endpoint: "https://objects.example", Bucket: "shared-bucket"}
	in := ConnectionInput{Revision: 1, Name: "Images", Purpose: "image", Driver: "s3", Location: &loc, Credentials: Credentials{AccessKey: "test", SecretKey: "secret"}}
	if _, err := SaveConnection(t.Context(), "", in); err != nil {
		t.Fatal(err)
	}
	loc.Endpoint = "objects.example:443"
	loc.Secure = true
	in.Purpose = "attachment"
	in.Revision = 2
	if _, err := SaveConnection(t.Context(), "", in); err == nil {
		t.Fatal("same bucket accepted for private attachments")
	}
	loc.Bucket = "private-bucket"
	if _, err := SaveConnection(t.Context(), "", in); err != nil {
		t.Fatalf("separate bucket rejected: %v", err)
	}
}

func TestNewImageConnectionDefaultsToServerUpload(t *testing.T) {
	setupProfiles(t)
	ctx := t.Context()
	setStoragePreference(t, "storage.driver", "database")
	if err := Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	in := ConnectionInput{Revision: 1, Name: "Images", Driver: "s3", Purpose: "image", Location: &p.Location{Endpoint: "https://s3.example.com", Bucket: "test-images", Region: "us-east-1"}, Credentials: Credentials{AccessKey: "test", SecretKey: "test-secret"}}
	id, err := SaveConnection(ctx, "", in)
	if err != nil {
		t.Fatal(err)
	}
	if err := SelectConnections(ctx, p.Settings{Revision: 2, ImageConnectionID: id, AttachmentConnectionID: p.Database}); err != nil {
		t.Fatal(err)
	}
	if ImageUploadMode() != p.UploadProxy {
		t.Fatal("new S3 connection enabled direct uploads")
	}
	if _, err := BeginDirectUpload(ctx, DirectUploadRequest{UserId: 1, Name: "new.png", ContentType: "image/png", Size: 1}); !errors.Is(err, ErrDirectUploadUnsupported) {
		t.Fatalf("unexpected direct upload: %v", err)
	}
	if _, err := SaveConnection(ctx, id, ConnectionInput{Revision: 3, UploadMode: new(p.UploadMode("invalid"))}); err == nil {
		t.Fatal("invalid mode accepted")
	}
	if _, err := SaveConnection(ctx, id, ConnectionInput{Revision: 3, UploadMode: new(p.UploadDirect)}); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveConnection(ctx, id, ConnectionInput{Revision: 4, Name: "Renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := Initialize(ctx); err != nil || ImageUploadMode() != p.UploadDirect {
		t.Fatalf("direct mode lost after restart: %v", err)
	}
	if _, err := SaveConnection(ctx, id, ConnectionInput{Revision: 5, UploadMode: new(p.UploadProxy)}); err != nil || ImageUploadMode() != p.UploadProxy {
		t.Fatalf("server mode not applied: %v", err)
	}
	in.Revision = 6
	in.ProxyUpload = new(false)
	legacyID, err := SaveConnection(ctx, "", in)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := p.WithContext(ctx).Connection(legacyID)
	if err != nil || legacy.UploadMode != p.UploadDirect {
		t.Fatalf("legacy client requested direct upload, got %q: %v", legacy.UploadMode, err)
	}
	in.Revision = 7
	in.ProxyUpload = nil
	in.Purpose = "attachment"
	in.Location.Bucket = "private-files"
	in.UploadMode = new(p.UploadDirect)
	if _, err := SaveConnection(ctx, "", in); err == nil {
		t.Fatal("direct private attachment upload accepted")
	}
}

type probeS3Client struct{ fakeS3Client }

func (client *probeS3Client) OpenObject(_ context.Context, name string) (io.ReadCloser, error) {
	if name != client.putName {
		return nil, errors.New("unexpected probe key")
	}
	return io.NopCloser(strings.NewReader(string(client.putData))), nil
}

func TestBrowserProbeChecksOwnerContentAndCleanup(t *testing.T) {
	setupProfiles(t)
	ctx := t.Context()
	setStoragePreference(t, "storage.driver", "database")
	if err := Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	// Test the saved connection before selecting it as the site's image destination.
	c := p.Connection{ID: "probe", Name: "Probe", Driver: S3Driver, Purpose: "image", UploadMode: p.UploadDirect}
	if err := p.WithContext(ctx).Save(&c); err != nil {
		t.Fatal(err)
	}
	row, err := p.WithContext(ctx).VersionedConnection(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	client := &probeS3Client{}
	clientCache.Lock()
	clientCache.entries[c.ID] = cachedClient{row, newS3Store(client)}
	clientCache.Unlock()
	t.Cleanup(func() { clientCache.Lock(); defer clientCache.Unlock(); delete(clientCache.entries, c.ID) })
	for _, outcome := range []string{"ok", "mismatch", "blocked"} {
		session, err := TestStorageUpload(ctx, c.ID, 42)
		if err != nil || session == nil {
			t.Fatalf("begin: %v", err)
		}
		name := session.Metadata.Name
		if client.presignName != name || client.presignExpiry != time.Minute {
			t.Fatal("missing browser PUT")
		}
		if err := FinishStorageProbe(ctx, c.ID, name, 43, true); !errors.Is(err, ErrDirectUploadOwnerMismatch) {
			t.Fatalf("other admin: %v", err)
		}
		if err := FinishStorageProbe(ctx, "other", name, 42, true); !errors.Is(err, ErrDirectUploadOwnerMismatch) {
			t.Fatalf("other connection: %v", err)
		}
		client.putName = name
		if outcome == "ok" {
			client.putData = []byte(name)
		}
		err = FinishStorageProbe(ctx, c.ID, name, 42, outcome != "blocked")
		if (err != nil) != (outcome == "mismatch") {
			t.Fatalf("%s: %v", outcome, err)
		}
		if client.removed != name {
			t.Fatal("probe not deleted")
		}
		if _, err := filedata.GetPendingFileMetadataByNameContext(ctx, name); err == nil {
			t.Fatal("pending probe not removed")
		}
	}
}

func TestClientRejectsLateCredentialsWithSameTimestamp(t *testing.T) {
	setupProfiles(t)
	a := p.Connection{ID: "rotation", Purpose: "image", Driver: S3Driver, UpdatedAt: time.Now(), Location: p.Location{Endpoint: "s3.example.org", Bucket: "test-images"}}
	if err := encrypt(&a, Credentials{AccessKey: "demo", SecretKey: "test-secret"}); err != nil {
		t.Fatal(err)
	}
	b := a
	if err := encrypt(&b, Credentials{AccessKey: "new", SecretKey: "new-secret"}); err != nil {
		t.Fatal(err)
	}
	if _, err := clientFor(p.VersionedConnection{Connection: a, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	next, err := clientFor(p.VersionedConnection{Connection: b, Revision: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clientFor(p.VersionedConnection{Connection: a, Revision: 1}); err == nil {
		t.Fatal("late credentials accepted")
	}
	if current, err := clientFor(p.VersionedConnection{Connection: b, Revision: 2}); err != nil || current != next {
		t.Fatal("new client lost")
	}
}

func TestWriteRejectsStaleTargetAfterMissedBroadcast(t *testing.T) {
	setupProfiles(t)
	setStoragePreference(t, "storage.driver", "database")
	ctx := t.Context()
	if err := Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	repo := p.WithContext(ctx)
	if err := repo.Change(1, func(tx p.Repository) error { return tx.Select("missing-profile", p.Database) }); err != nil {
		t.Fatal(err)
	}
	if _, err := ImageWriter(ctx); err == nil {
		t.Fatal("stale write target used after revision change")
	}
}
