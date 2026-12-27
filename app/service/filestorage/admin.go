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
		o.Connections = append(o.Connections, ConnectionView{c, map[string]bool{"accessKey": s.AccessKey != "", "secretKey": s.SecretKey != "", "sessionToken": s.SessionToken != "", "username": s.Username != "", "password": s.Password != ""}})
	}
	return o, nil
}

type ConnectionInput struct {
	Revision          uint64      `json:"revision"`
	Name              string      `json:"name"`
	Driver            string      `json:"driver"`
	Purpose           string      `json:"purpose"`
	Location          *p.Location `json:"location"`
	Region            *string     `json:"region"`
	Credentials       Credentials `json:"credentials"`
	ClearSessionToken bool        `json:"clearSessionToken"`
	ProxyUpload       *bool       `json:"proxyUpload"`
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
		c := p.Connection{ID: id, Driver: in.Driver, Purpose: in.Purpose}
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
		if in.Location != nil {
			c.Location = *in.Location
		}
		if in.Region != nil {
			c.Location.Region = *in.Region
		}
        if in.ProxyUpload != nil {
            c.Location.ProxyUpload = *in.ProxyUpload
        }	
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
	store, err := loadStore(ctx, id, "", "")
	if err != nil {
		return err
	}
	if id == p.Database {
		return errors.New("select an external connection")
	}
	name := "gooseforum-probe-" + uuid.NewString()
	data := []byte(uuid.NewString())
	testCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	err = store.Put(testCtx, WriteRequest{Name: name, Size: int64(len(data)), ContentType: "application/octet-stream", Body: bytes.NewReader(data), Data: data})
	stage := "write"
	if err == nil {
		stage = "read"
		var o *StoredObject
		o, err = store.Open(testCtx, name)
		if err == nil {
			var result []byte
			result, err = io.ReadAll(io.LimitReader(o.Body, int64(len(data)+1)))
			o.Body.Close()
			if !bytes.Equal(result, data) {
				err = errors.New("content differs")
			}
		}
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
