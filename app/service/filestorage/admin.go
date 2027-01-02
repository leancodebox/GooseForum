package filestorage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
)

var ErrConflict = p.ErrConflict

type ConnectionView struct {
	p.Connection
	Configured map[string]bool `json:"configured"`
}

type Overview struct {
	p.Settings
	Connections []ConnectionView `json:"connections"`
}

func StorageOverview(ctx context.Context) (o Overview, err error) {
	settings, rows, err := p.WithContext(ctx).Overview()
	if err != nil {
		return o, err
	}
	o.Settings = settings
	o.Connections = make([]ConnectionView, 0, len(rows))
	for _, c := range rows {
		s, err := decrypt(c)
		if err != nil {
			return o, err
		}
		c.UploadMode = c.EffectiveUploadMode()
		o.Connections = append(o.Connections, ConnectionView{c, map[string]bool{"accessKey": s.AccessKey != "", "secretKey": s.SecretKey != "", "sessionToken": s.SessionToken != "", "username": s.Username != "", "password": s.Password != ""}})
	}
	return o, nil
}

type ConnectionInput struct {
	Revision          uint64        `json:"revision"`
	Name              string        `json:"name"`
	Driver            string        `json:"driver"`
	Purpose           string        `json:"purpose"`
	Location          *p.Location   `json:"location"`
	Region            *string       `json:"region"`
	UploadMode        *p.UploadMode `json:"uploadMode"`
	ProxyUpload       *bool         `json:"proxyUpload"`
	Credentials       Credentials   `json:"credentials"`
	ClearSessionToken bool          `json:"clearSessionToken"`
}

func changeStorage(ctx context.Context, rev uint64, change func(p.Repository) error) error {
	if err := p.WithContext(ctx).Change(rev, change); err != nil {
		return err
	}
	return storageChanges.Changed(ctx)
}

func SaveConnection(ctx context.Context, id string, in ConnectionInput) (string, error) {
	create := id == ""
	if create {
		id = uuid.NewString()
	}
	err := changeStorage(ctx, in.Revision, func(tx p.Repository) error {
		c := p.Connection{ID: id, Driver: in.Driver, Purpose: in.Purpose, UploadMode: p.UploadProxy}
		var old Credentials
		if !create {
			var err error
			c, err = tx.Connection(id)
			if err != nil {
				return err
			}
			if in.Driver != "" || in.Purpose != "" || in.Location != nil && (id != p.Legacy || c.Credentials != "") {
				return errors.New("connection location is fixed")
			}
			old, err = decrypt(c)
			if err != nil {
				return err
			}
		}
		if in.Name != "" || create {
			c.Name = strings.TrimSpace(in.Name)
		}
		if c.Name == "" || len(c.Name) > 128 || (c.Purpose != "image" && c.Purpose != "attachment") {
			return errors.New("invalid connection name or purpose")
		}
		mode := c.EffectiveUploadMode()
		if in.Location != nil {
			c.Location = *in.Location
		}
		if in.Region != nil {
			c.Location.Region = *in.Region
		}
		imageS3 := c.Driver == S3Driver && c.Purpose == "image"
		if in.UploadMode != nil {
			mode = *in.UploadMode
		} else if imageS3 && in.ProxyUpload != nil {
			// Older clients send an explicit boolean instead of uploadMode.
			mode = p.UploadDirect
			if *in.ProxyUpload {
				mode = p.UploadProxy
			}
		}
		if mode != p.UploadProxy && (mode != p.UploadDirect || !imageS3) {
			return errors.New("invalid upload mode for connection")
		}
		c.UploadMode = mode
		// Older nodes still use this flag during a rolling upgrade.
		c.Location.ProxyUpload = imageS3 && mode == p.UploadProxy
		s := in.Credentials
		if s.AccessKey == "" {
			s.AccessKey = old.AccessKey
		}
		if s.SecretKey == "" {
			s.SecretKey = old.SecretKey
		}
		if s.Username == "" {
			s.Username = old.Username
		}
		if s.Password == "" {
			s.Password = old.Password
		}
		if in.ClearSessionToken {
			s.SessionToken = ""
		} else if s.SessionToken == "" {
			s.SessionToken = old.SessionToken
		}
		if _, err := build(c, s); err != nil {
			return err
		}
		if c.Driver == S3Driver && in.Location != nil {
			others, err := tx.OtherS3Locations(c.Purpose)
			if err != nil {
				return err
			}
			endpoint := bucketEndpoint(c.Location)
			for _, other := range others {
				host := bucketEndpoint(other.Location)
				if strings.EqualFold(host, endpoint) && strings.TrimSpace(other.Location.Bucket) == strings.TrimSpace(c.Location.Bucket) {
					return errors.New("images and private attachments require separate buckets")
				}
			}
		}
		if err := encrypt(&c, s); err != nil {
			return err
		}
		return tx.Save(&c)
	})
	return id, err
}

// Compare effective host and port, including an implicit HTTP(S) port.
func bucketEndpoint(location p.Location) string {
	host, secure, err := normalizeS3Endpoint(location.Endpoint, location.Secure)
	if err != nil {
		return ""
	}
	endpoint := url.URL{Host: host}
	port := endpoint.Port()
	if port == "" {
		port = "80"
		if secure {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.TrimSuffix(endpoint.Hostname(), "."), port)
}

func SelectConnections(ctx context.Context, settings p.Settings) error {
	return changeStorage(ctx, settings.Revision, func(tx p.Repository) error {
		for purpose, id := range map[string]string{"image": settings.ImageConnectionID, "attachment": settings.AttachmentConnectionID} {
			if id == p.Database {
				continue
			}
			c, err := tx.Connection(id)
			if err != nil {
				return err
			}
			if c.Purpose != purpose || c.Archived {
				return errors.New("unavailable write target")
			}
			s, err := decrypt(c)
			if err != nil {
				return err
			}
			if _, err = build(c, s); err != nil {
				return err
			}
		}
		return tx.Select(settings.ImageConnectionID, settings.AttachmentConnectionID)
	})
}

func SetArchived(ctx context.Context, id string, rev uint64, archived bool) error {
	return changeStorage(ctx, rev, func(tx p.Repository) error {
		if archived {
			s, err := tx.Settings()
			if err != nil {
				return err
			}
			if id == s.ImageConnectionID || id == s.AttachmentConnectionID {
				return ErrConflict
			}
		}
		return tx.SetArchived(id, archived)
	})
}

type ProbeError struct{ Stage, Object string }

func (e *ProbeError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("probe %s failed %s", e.Stage, e.Object))
}

func TestConnection(ctx context.Context, id string) error {
	_, err := TestStorageUpload(ctx, id, 0)
	return err
}

// TestStorageUpload also starts a browser PUT when the caller requests it with an admin ID.
func TestStorageUpload(ctx context.Context, id string, adminID uint64) (*DirectUploadSession, error) {
	if id == p.Database {
		return nil, errors.New("select an external connection")
	}
	c, err := p.WithContext(ctx).VersionedConnection(id)
	if err != nil {
		return nil, err
	}
	store, err := clientFor(c)
	if err != nil {
		return nil, err
	}
	testCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := testServerUpload(testCtx, store); err != nil {
		return nil, err
	}
	mode := c.EffectiveUploadMode()
	if adminID == 0 || mode != p.UploadDirect {
		return nil, nil
	}
	// Keep probes pending so the existing expiry job cleans up interrupted tests.
	service := &Service{connectionID: c.ID, writeStore: store, uploadMode: mode, repository: databaseMetadataRepository{}}
	name := browserProbePrefix + uuid.NewString()
	return service.BeginDirectUpload(testCtx, DirectUploadRequest{
		Name: name, ContentType: "application/octet-stream", Size: int64(len(name)),
		UserId: adminID, ExpiresIn: time.Minute,
	})
}

const browserProbePrefix = "gooseforum-browser-probe-"

func FinishStorageProbe(ctx context.Context, id, name string, adminID uint64, uploaded bool) error {
	if adminID == 0 || !strings.HasPrefix(name, browserProbePrefix) {
		return ErrDirectUploadOwnerMismatch
	}
	service := current()
	meta, err := service.repository.GetPending(ctx, name)
	if err != nil {
		return err
	}
	if meta.UserId != adminID || meta.StorageConnectionID != id {
		return ErrDirectUploadOwnerMismatch
	}
	store, err := objectStore(ctx, *meta)
	if err != nil {
		return err
	}
	if uploaded {
		readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if readProbe(readCtx, store, name, []byte(name)) != nil {
			err = &ProbeError{Stage: "browser read"}
		}
	}
	if service.rollbackStore(ctx, store, name, nil) != nil {
		return &ProbeError{"cleanup", name}
	}
	return err
}

func readProbe(ctx context.Context, store Store, name string, data []byte) error {
	o, err := store.Open(ctx, name)
	if err != nil {
		return err
	}
	defer o.Body.Close()
	result, err := io.ReadAll(io.LimitReader(o.Body, int64(len(data)+1)))
	if err != nil {
		return err
	}
	if !bytes.Equal(result, data) {
		return errors.New("content differs")
	}
	return nil
}

func testServerUpload(ctx context.Context, store Store) error {
	name := "gooseforum-probe-" + uuid.NewString()
	data := []byte(uuid.NewString())
	err := store.Put(ctx, WriteRequest{Name: name, Size: int64(len(data)), ContentType: "application/octet-stream", Body: bytes.NewReader(data), Data: data})
	stage := "write"
	if err == nil {
		stage = "read"
		err = readProbe(ctx, store, name, data)
	}
	cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer stop()
	if store.Delete(cleanup, name) != nil {
		return &ProbeError{"cleanup", name}
	}
	if err != nil {
		return &ProbeError{Stage: stage}
	}
	return nil
}
