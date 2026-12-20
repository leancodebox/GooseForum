package indexnow

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

var client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var slots = make(chan struct{}, 4)
var last atomic.Pointer[Result]

type Result struct {
	At     time.Time `json:"at"`
	Status int       `json:"status"`
	site   string
}

func SiteURL() (site, status string) {
	return origin(hotdataserve.GetSiteSettingsConfigCache().SiteUrl)
}

func origin(raw string) (site, status string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "missing"
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil ||
		!strings.Contains(u.Hostname(), ".") || u.RawQuery != "" || u.Fragment != "" {
		return "", "invalid"
	}
	if strings.Trim(u.EscapedPath(), "/") != "" {
		return "", "path"
	}
	return u.Scheme + "://" + u.Host, "ready"
}

func Last(site string) *Result {
	if r := last.Load(); r != nil && r.site == site {
		return r
	}
	return nil
}

func Notify(path string) {
	select {
	case slots <- struct{}{}:
		go func() { defer func() { <-slots }(); submit(path) }()
	default:
		slog.Warn("IndexNow busy, skipping submission")
	}
}

func Test() *Result {
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
		return submit("/")
	default:
		return nil
	}
}

func submit(path string) *Result {
	cfg := hotdataserve.GetSEOConfigCache().IndexNow
	site, _ := SiteURL()
	if !cfg.Enabled || cfg.Key == "" || site == "" {
		return nil
	}
	status, err := send(client, site, cfg.Key, path)
	if err != nil || (status != 200 && status != 202) {
		slog.Warn("IndexNow submission failed", "status", status, "error", err)
	}
	r := &Result{At: time.Now(), Status: status, site: site}
	last.Store(r)
	return r
}

func send(c *http.Client, site, key, path string) (int, error) {
	u, err := url.Parse(site)
	if err != nil {
		return 0, err
	}
	body, err := json.Marshal(map[string]any{"host": u.Hostname(), "key": key, "keyLocation": site + "/indexnow-key.txt", "urlList": []string{site + path}})
	if err != nil {
		return 0, err
	}
	resp, err := c.Post("https://api.indexnow.org/indexnow", "application/json", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}
