package iplocationservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime/multipart"
	"net/netip"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/leancodebox/GooseForum/app/bundles/iplocation"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
)

const MaxFileSize = 128 << 20

var saving = make(chan struct{}, 1)

func settings() (pageConfig.IPLocationConfig, string, error) {
	raw, _ := hotdataserve.RawPageConfig(pageConfig.IPLocationSettings)
	var cfg pageConfig.IPLocationConfig
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil || (cfg.Provider != "" && keys(cfg.Provider) == nil) {
			// A broken snapshot must still be replaceable, but never expose partially decoded data.
			return pageConfig.IPLocationConfig{Revision: digest([]byte(raw))}, raw, iplocation.ErrDatabase
		}
	}
	return cfg, raw, nil
}

type Status struct {
	pageConfig.IPLocationConfig
	State          string `json:"state"`
	ActiveRevision string `json:"activeRevision"`
}

func Current() Status {
	live.mu.RLock()
	defer live.mu.RUnlock()
	return live.status
}

func keys(provider string) []string {
	switch provider {
	case "maxmind":
		return []string{"city", "network"}
	case "ip2region":
		return []string{"v4", "v6"}
	}
	return nil
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func objectName(f pageConfig.IPDatabase) string {
	if f.ID == "" {
		if _, err := hex.DecodeString(f.Digest); err != nil || len(f.Digest) != 64 {
			return ""
		}
		return "attachment-ip-location-" + f.Digest
	}
	if uuid.Validate(f.ID) != nil {
		return ""
	}
	return "attachment-ip-location-" + f.ID
}

func discard(ctx context.Context, names []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	for _, name := range names {
		if err := filestorage.Attachments().DeleteIfExists(ctx, name); err != nil {
			slog.Warn("IP database cleanup failed", "name", name, "error", err)
		}
	}
}

func read(ctx context.Context, f pageConfig.IPDatabase) ([]byte, error) {
	if _, err := hex.DecodeString(f.Digest); err != nil || len(f.Digest) != 64 || f.Size <= 0 || f.Size > MaxFileSize {
		return nil, iplocation.ErrDatabase
	}
	object, err := filestorage.Attachments().Open(ctx, objectName(f))
	if err != nil {
		return nil, err
	}
	defer object.Body.Close()
	if object.Metadata.Size != f.Size {
		return nil, iplocation.ErrDatabase
	}
	b := make([]byte, f.Size)
	if _, err = io.ReadFull(object.Body, b); err != nil || digest(b) != f.Digest {
		return nil, iplocation.ErrDatabase
	}
	return b, nil
}

func open(ctx context.Context, cfg pageConfig.IPLocationConfig, uploaded map[string][]byte, preview bool) (p iplocation.Provider, err error) {
	defer func() {
		if recover() != nil {
			p = nil
			err = iplocation.ErrDatabase
		}
	}()
	var data [2][]byte
	for i, key := range keys(cfg.Provider) {
		f, exists := cfg.Files[key]
		if !exists {
			continue
		}
		data[i] = uploaded[key]
		if data[i] == nil {
			data[i], err = read(ctx, f)
			if err != nil {
				return nil, err
			}
		}
	}
	switch cfg.Provider {
	case "maxmind":
		return iplocation.OpenMaxMind(data[0], data[1])
	case "ip2region":
		db, err := iplocation.OpenMappedXDB(data[0], data[1], cfg.XDBFormat, cfg.XDBFields, preview)
		if err != nil {
			return nil, err
		}
		return db, nil
	}
	return nil, iplocation.ErrDatabase
}

func Save(ctx context.Context, userID uint64, form *multipart.Form) error {
	return process(ctx, userID, form, nil)
}

func Preview(ctx context.Context, form *multipart.Form) (iplocation.XDBPreview, error) {
	var result iplocation.XDBPreview
	err := process(ctx, 0, form, &result)
	return result, err
}

func process(ctx context.Context, userID uint64, form *multipart.Form, preview *iplocation.XDBPreview) error {
	select {
	case saving <- struct{}{}:
		defer func() { <-saving }()
	default:
		return pageConfig.ErrSettingsConflict
	}
	get := func(key string) string {
		if v := form.Value[key]; len(v) == 1 {
			return v[0]
		}
		return ""
	}
	cfg, raw, _ := settings()
	if cfg.Revision != get("revision") {
		return pageConfig.ErrSettingsConflict
	}
	provider := get("provider")
	if provider != "off" && keys(provider) == nil {
		return iplocation.ErrDatabase
	}
	var ip netip.Addr
	if preview != nil {
		var ok bool
		ip, ok = iplocation.PublicIP(get("ip"))
		if provider != "ip2region" || !ok {
			return iplocation.ErrDatabase
		}
	}
	if provider == "ip2region" && form.Value["xdbFormat"] != nil {
		cfg.XDBFormat = get("xdbFormat")
		if cfg.XDBFormat == "" {
			return iplocation.ErrDatabase
		}
		cfg.XDBFields = nil
		if cfg.XDBFormat == "custom" {
			cfg.XDBFields = form.Value["xdbField"]
		}
	}
	if provider == "off" {
		provider = ""
	}
	previous := maps.Clone(cfg.Files)
	cfg.Provider = provider
	if cfg.Files == nil {
		cfg.Files = make(map[string]pageConfig.IPDatabase)
	}
	uploaded := make(map[string][]byte)
	for _, key := range keys(provider) {
		if get("remove_"+key) == "1" {
			delete(cfg.Files, key)
		}
		files := form.File[key]
		if len(files) == 0 {
			continue
		}
		f := files[0]
		if len(files) != 1 || f.Size <= 0 || f.Size > MaxFileSize || len(f.Filename) > 255 {
			return iplocation.ErrDatabase
		}
		file, err := f.Open()
		if err != nil {
			return err
		}
		data := make([]byte, f.Size)
		_, err = io.ReadFull(file, data)
		file.Close()
		if err != nil {
			return err
		}
		uploaded[key] = data
		cfg.Files[key] = pageConfig.IPDatabase{ID: uuid.NewString(), Name: filepath.Base(f.Filename), Digest: digest(data), Size: f.Size}
	}
	if len(uploaded) != len(form.File) {
		return iplocation.ErrDatabase
	}
	if provider != "" {
		p, err := open(ctx, cfg, uploaded, preview != nil)
		if err != nil {
			return err
		}
		if preview != nil {
			defer p.Close()
			db, ok := p.(*iplocation.XDB)
			if !ok {
				return iplocation.ErrDatabase
			}
			*preview, err = db.Preview(ctx, ip)
			return err
		}
		p.Close()
	}
	cfg.UpdatedAt = time.Now().UnixMilli()
	cfg.Revision = uuid.NewString()
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	// Every upload owns its object, even when re-uploading the same bytes to repair storage.
	var created []string
	for key, content := range uploaded {
		name := objectName(cfg.Files[key])
		_, err = filestorage.Attachments().Put(ctx, filestorage.PutRequest{
			Name: name, UserId: userID, ContentType: "application/octet-stream", Size: int64(len(content)), Data: content,
		})
		if err != nil {
			discard(ctx, created)
			return err
		}
		created = append(created, name)
	}
	if err = pageConfig.SaveVersionedSettings(pageConfig.IPLocationSettings, raw, string(data)); err != nil {
		if errors.Is(err, pageConfig.ErrSettingsConflict) {
			discard(ctx, created)
		}
		return err
	}
	var retired []string
	for key, file := range previous {
		if name := objectName(file); name != "" && name != objectName(cfg.Files[key]) {
			retired = append(retired, name)
		}
	}
	defer discard(ctx, retired)
	if err = hotdataserve.PageConfigsChanged(context.WithoutCancel(ctx)); err != nil {
		slog.Warn("IP location configuration saved; refresh failed", "error", err)
		return err
	}
	return nil
}
