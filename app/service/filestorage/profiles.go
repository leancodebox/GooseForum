package filestorage

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
)

type Credentials struct {
	AccessKey    string `json:"accessKey,omitempty"`
	SecretKey    string `json:"secretKey,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
}

var keyError = errors.New("storage credential key unavailable")

func credentialCipher() (cipher.AEAD, error) {
	secret, err := base64.RawURLEncoding.Strict().DecodeString(preferences.SecretKey())
	defer clear(secret)
	if err != nil || len(secret) != 32 {
		return nil, keyError
	}
	key, err := hkdf.Key(sha256.New, secret, nil, "gooseforum/storage/credentials/v1", 32)
	defer clear(key)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(b)
}

func encrypt(c *p.Connection, s Credentials) error {
	a, err := credentialCipher()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(s)
	if err != nil {
		return err
	}
	defer clear(plain)
	c.Credentials = "v1:" + base64.RawStdEncoding.EncodeToString(a.Seal(nil, nil, plain, []byte(c.ID+":"+c.Driver)))
	return nil
}

func decrypt(c p.Connection) (s Credentials, err error) {
	if c.Credentials == "" {
		return s, nil
	}
	a, err := credentialCipher()
	if err != nil {
		return s, err
	}
	raw, ok := strings.CutPrefix(c.Credentials, "v1:")
	data, err := base64.RawStdEncoding.DecodeString(raw)
	if !ok || err != nil || len(data) < a.Overhead() {
		return s, keyError
	}
	plain, err := a.Open(nil, nil, data, []byte(c.ID+":"+c.Driver))
	if err != nil {
		return s, keyError
	}
	defer clear(plain)
	err = json.Unmarshal(plain, &s)
	return
}

func build(c p.Connection, s Credentials) (Store, error) {
	l := c.Location
	switch c.Driver {
	case S3Driver:
		if c.Purpose == "attachment" && l.PublicURL != "" {
			return nil, errors.New("private attachments require an empty public URL")
		}
		return NewS3Store(S3Config{Endpoint: l.Endpoint, Bucket: l.Bucket, Region: l.Region, Secure: l.Secure, PathStyle: l.PathStyle, PublicURL: l.PublicURL, AccessKey: s.AccessKey, SecretKey: s.SecretKey, SessionToken: s.SessionToken})
	case "openlist":
		if c.Purpose == "attachment" {
			return newOpenList(l, s)
		}
	}
	return nil, errors.New("unsupported storage driver or purpose")
}

func Initialize(ctx context.Context) error {
	err := p.WithContext(ctx).Initialize(func(tx p.Repository) error {
		driver, legacy, secrets := legacyImageConnection()
		if driver != "" && driver != p.Database && driver != S3Driver {
			return errors.New("unknown legacy storage driver")
		}
		if _, err := build(legacy, secrets); err == nil {
			if err = encrypt(&legacy, secrets); err != nil {
				return err
			}
		} else {
			if driver == S3Driver {
				return err
			}
			exists, err := tx.HasLegacyS3Files()
			if err != nil || !exists {
				return err
			}
		}
		if err := tx.Save(&legacy); err != nil {
			return err
		}
		if driver == S3Driver {
			return tx.Select(p.Legacy, p.Database)
		}
		return nil
	})
	if err != nil {
		return err
	}
	defaultMu.Lock()
	defaultService = &Service{purpose: "image", repository: databaseMetadataRepository{}}
	defaultMu.Unlock()
	urlconfig.EnableStorageProfiles()
	return nil
}

func Attachments() *Service {
	if current().purpose != "" {
		return &Service{purpose: "attachment", repository: databaseMetadataRepository{}}
	}
	return mustNew(NewDatabaseStore())
}

func ImageWriter(ctx context.Context) (*Service, error) { return current().forWrite(ctx) }
func (service *Service) forWrite(ctx context.Context) (*Service, error) {
	if service.purpose == "" || service.writeStore != nil {
		return service, nil
	}
	// Select the write target and its credentials in one database snapshot.
	id, c, err := p.WithContext(ctx).WriteTarget(service.purpose)
	if err != nil {
		return nil, err
	}
	var store Store = NewDatabaseStore()
	if id != p.Database {
		if id == "" || id != c.ID || c.Purpose != service.purpose || c.Archived {
			return nil, errors.New("invalid storage write target")
		}
		var err error
		store, err = clientFor(c)
		if err != nil {
			return nil, err
		}
	}
	s := *service
	s.connectionID = id
	s.writeStore = store
	return &s, nil
}

func objectStore(ctx context.Context, m Metadata) (Store, error) {
	return loadStore(ctx, p.ResolveID(m.StorageDriver, m.StorageConnectionID), m.StorageDriver, "")
}

// Keep SDK transports and login tokens across operations. Each lookup checks the
// persisted profile so credential changes take effect on every forum instance.
type cachedClient struct {
	profile p.Connection
	store   Store
}

var clientCache = struct {
	sync.Mutex
	entries map[string]cachedClient
}{entries: make(map[string]cachedClient)}

func loadStore(ctx context.Context, id, driver, purpose string) (Store, error) {
	if id == p.Database && (driver == "" || driver == p.Database) {
		return NewDatabaseStore(), nil
	}
	c, err := p.WithContext(ctx).Connection(id)
	if err != nil {
		return nil, err
	}
	if driver != "" && driver != c.Driver || purpose != "" && purpose != c.Purpose {
		return nil, errors.New("storage connection mismatch")
	}
	return clientFor(c)
}

func clientFor(c p.Connection) (Store, error) {
	id := c.ID
	clientCache.Lock()
	defer clientCache.Unlock()
	if entry, ok := clientCache.entries[id]; ok && entry.profile == c {
		return entry.store, nil
	}
	secrets, err := decrypt(c)
	if err != nil {
		return nil, err
	}
	store, err := build(c, secrets)
	if err == nil {
		clientCache.entries[id] = cachedClient{c, store}
	}
	return store, err
}
