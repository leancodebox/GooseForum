package sitebundle

import (
	"encoding/json/v2"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	_ "golang.org/x/image/webp"
)

// About is display-only metadata. Never persist it in the release or run it as code.
type About struct {
	Format  int                  `json:"format"`
	Author  string               `json:"author,omitempty"`
	Summary string               `json:"summary,omitempty"`
	Cover   string               `json:"cover,omitempty"`
	Links   map[string]string    `json:"links,omitempty"`
	Slots   map[string]SlotAbout `json:"slots,omitempty"`
	Invalid bool                 `json:"invalid,omitempty"`
}
type SlotAbout struct {
	Description string `json:"description,omitempty"`
	Desktop     string `json:"desktop,omitempty"`
	Mobile      string `json:"mobile,omitempty"`
	Docs        string `json:"docs,omitempty"`
	Plugins     string `json:"plugins,omitempty"`
}

func (m *Manager) about(digest string) *About {
	return m.readAbout(digest, true)
}

func (m *Manager) readAbout(digest string, includeSlots bool) *About {
	if !validDigest(digest) {
		return nil
	}
	root, err := os.OpenRoot(filepath.Join(m.dir, digest))
	if err != nil {
		return nil
	}
	defer root.Close()
	file, err := root.Open("assets/about.json")
	if err != nil {
		return nil
	}
	defer file.Close()
	const limit = 32 << 10
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	var a About
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &a) != nil || a.Format != 1 || len(a.Slots) > 64 {
		return &About{Invalid: true}
	}
	a.Invalid = false
	plain := func(s string, n int) string {
		if utf8.RuneCountInString(s) > n {
			a.Invalid = true
			return ""
		}
		return strings.TrimSpace(s)
	}
	link := func(s string) string {
		if s == "" {
			return ""
		}
		u, err := url.Parse(s)
		if err != nil || len(s) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.Contains(s, "\\") {
			a.Invalid = true
			return ""
		}
		return u.String()
	}
	picture := func(name string) string {
		if name == "" {
			return ""
		}
		if validPicture(root, name) {
			return "/site-assets/" + digest + "/" + name
		}
		a.Invalid = true
		return ""
	}
	a.Author = plain(a.Author, 100)
	a.Summary = plain(a.Summary, 500)
	a.Cover = picture(a.Cover)
	for k, v := range a.Links {
		switch k {
		case "homepage", "source", "docs", "releases", "demo", "plugins":
			a.Links[k] = link(v)
		default:
			delete(a.Links, k)
		}
	}
	if !includeSlots {
		a.Slots = nil
		return &a
	}
	for k, s := range a.Slots {
		if !idPattern.MatchString(k) {
			delete(a.Slots, k)
			a.Invalid = true
			continue
		}
		s.Description = plain(s.Description, 500)
		s.Desktop = picture(s.Desktop)
		s.Mobile = picture(s.Mobile)
		s.Docs = link(s.Docs)
		s.Plugins = link(s.Plugins)
		a.Slots[k] = s
	}
	return &a
}

func validPicture(root *os.Root, name string) bool {
	if !validAsset(name) {
		return false
	}
	format := map[string]string{".jpg": "jpeg", ".jpeg": "jpeg", ".png": "png", ".webp": "webp"}[path.Ext(name)]
	if format == "" {
		return false
	}
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 3<<20 {
		return false
	}
	cfg, actual, err := image.DecodeConfig(io.LimitReader(f, 128<<10))
	return err == nil && actual == format && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 4096 && cfg.Height <= 4096 && cfg.Width*cfg.Height <= 8000000
}

type AdminCatalog struct {
	Catalog
	About map[string]*About `json:"about,omitempty"`
}

func (m *Manager) AdminCatalog(c Catalog) AdminCatalog {
	out := AdminCatalog{Catalog: c, About: map[string]*About{}}
	for _, p := range c.Packages {
		if a := m.readAbout(p.Digest, false); a != nil {
			out.About[p.Digest] = a
		}
	}
	return out
}

type AdminPluginView struct {
	PluginView
	Published map[string]bool   `json:"published"`
	About     map[string]*About `json:"about,omitempty"`
}

func (m *Manager) AdminPlugins(digest string, v PluginView) AdminPluginView {
	out := AdminPluginView{PluginView: v, About: map[string]*About{}, Published: map[string]bool{}}
	// The theme being inspected need not be the one serving requests.
	if current := m.Current(); current != nil && len(current.PublishedSlots) != 0 {
		var slots map[string]publishedSlot
		if json.Unmarshal(current.PublishedSlots, &slots) == nil {
			for _, slot := range slots {
				for _, plugin := range slot.Plugins {
					out.Published[plugin.Digest] = true
				}
			}
		}
	}
	if a := m.about(digest); a != nil {
		out.About[digest] = a
	}
	for _, p := range v.Packages {
		if a := m.readAbout(p.Digest, false); a != nil {
			out.About[p.Digest] = a
		}
	}
	return out
}
