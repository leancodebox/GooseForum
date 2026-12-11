// Package sitebundle loads a read-only snapshot of a configured site theme.
package sitebundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type Manifest struct {
	Format        int      `json:"format"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Version       string   `json:"version"`
	PageMajor     int      `json:"pageMajor"`
	Entry         string   `json:"entry"`
	Styles        []string `json:"styles"`
	UseSiteColors bool     `json:"useSiteColors"`
}

type Bundle struct {
	Slots        []Slot
	InvalidSlots bool
	Manifest
	Fields         []Field
	InvalidFields  bool
	Settings       json.RawMessage
	PublishedSlots json.RawMessage
	Revision       uint64
	Digest         string
	Prefix         string
	dir            string
}

var (
	idPattern      = regexp.MustCompile("^[a-z][a-z0-9-]{0,63}$")
	versionPattern = regexp.MustCompile("^[0-9]+[.][0-9]+[.][0-9]+$")
	assetPattern   = regexp.MustCompile("^assets/[a-zA-Z0-9_./-]+[.](js|mjs|css|json|png|jpe?g|gif|webp|svg|avif|ico|woff2?|ttf|otf)$")
)

const MaxSize = 25 << 20

func readBundle(dir, digest string) (*Bundle, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := root.ReadFile("theme.json")
	if err != nil {
		return nil, err
	}
	b := &Bundle{Digest: digest, Prefix: "/site-assets/" + digest + "/", dir: dir}
	if err := json.Unmarshal(data, &b.Manifest); err != nil {
		return nil, fmt.Errorf("theme.json: %w", err)
	}
	if b.Format != 1 || b.PageMajor != 1 || !idPattern.MatchString(b.ID) || b.ID == Builtin || strings.TrimSpace(b.Name) == "" || !versionPattern.MatchString(b.Version) {
		return nil, ErrInvalid
	}
	valid := func(name string) bool {
		if !validAsset(name) {
			return false
		}
		info, err := root.Stat(name)
		return err == nil && info.Mode().IsRegular() && info.Size() > 0
	}
	if !valid(b.Entry) || (path.Ext(b.Entry) != ".js" && path.Ext(b.Entry) != ".mjs") {
		return nil, ErrInvalid
	}
	for _, style := range b.Styles {
		if path.Ext(style) != ".css" || !valid(style) {
			return nil, ErrInvalid
		}
	}
	fields, ok := parseFields(data)
	b.Fields, b.InvalidFields = fields, !ok
	b.Slots, b.InvalidSlots = parseSlots(data)
	b.Settings = json.RawMessage("{}")
	return b, nil
}

func validAsset(name string) bool {
	return fs.ValidPath(name) && assetPattern.MatchString(name)
}

func extract(data []byte, dir, manifest string) error {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > 2000 {
		return ErrInvalid
	}
	remaining := int64(100 << 20)
	for _, f := range archive.File {
		name := f.Name
		if f.FileInfo().IsDir() && fs.ValidPath(strings.TrimSuffix(name, "/")) && strings.HasPrefix(name, "assets/") {
			continue
		}
		if !f.Mode().IsRegular() || (name != manifest && !validAsset(name)) {
			return ErrInvalid
		}
		limit := remaining
		if name == manifest {
			limit = min(limit, 256<<10)
		}
		if f.UncompressedSize64 > uint64(limit) {
			return ErrInvalid
		}
		filename := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0750); err != nil {
			return err
		}
		out, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
		if errors.Is(err, fs.ErrExist) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		reader, err := f.Open()
		if err != nil {
			out.Close()
			return ErrInvalid
		}
		n, copyErr := io.Copy(out, io.LimitReader(reader, limit+1))
		reader.Close()
		if err := out.Close(); err != nil {
			return err
		}
		if copyErr != nil || n > limit {
			return ErrInvalid
		}
		remaining -= n
	}
	return nil
}

func (b *Bundle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, matched := strings.CutPrefix(r.URL.Path, b.Prefix)
	w.Header().Set("Cache-Control", "no-store")
	if !matched || !validAsset(name) {
		http.NotFound(w, r)
		return
	}
	file, err := os.OpenInRoot(b.dir, filepath.FromSlash(name))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.NotFound(w, r)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
