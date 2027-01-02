package aiservice

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/endpoint"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

var clients endpoint.Pool

func init() {
	hotdataserve.OnPageConfigChange(func(context.Context) error {
		cfg, _, err := read()
		clients.Reset(cfg.Revision)
		return err
	}, pageConfig.AISettings)
}

var blocked = endpoint.ErrBlocked
var throttled = errors.New("aiLimit")

type usage struct {
	active int
	calls  []time.Time
}

var quotas = map[string]*usage{}
var mu sync.Mutex

func (p Provider) acquire() (func(), error) {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now()
	for id, v := range quotas {
		for len(v.calls) > 0 && now.Sub(v.calls[0]) >= time.Minute {
			v.calls = v.calls[1:]
		}
		if v.active == 0 && len(v.calls) == 0 {
			delete(quotas, id)
		}
	}
	v := quotas[p.ID]
	if v == nil {
		v = &usage{}
		quotas[p.ID] = v
	}
	if v.active >= p.Concurrency || len(v.calls) >= p.RPM {
		return nil, throttled
	}
	v.active++
	v.calls = append(v.calls, now)
	return func() { mu.Lock(); v.active--; mu.Unlock() }, nil
}

func (p Provider) client(ctx context.Context) (*http.Client, error) {
	if p.revision != 0 && !sharedcache.SingleInstance() {
		if err := pageConfig.CheckRevision(ctx, pageConfig.AISettings, p.revision); err != nil {
			return nil, err
		}
	}
	target, err := url.Parse(p.BaseURL)
	if err != nil {
		return nil, invalid
	}
	// Plain HTTP model endpoints are only supported on local networks.
	localOnly := target.Scheme == "http"
	if p.Proxy.Mode == "custom" {
		// A proxy can resolve the destination again, even over a reused connection.
		if _, err = endpoint.Resolve(ctx, target.Hostname(), localOnly); err != nil {
			return nil, err
		}
	}
	return clients.Client(p.ID, p.revision, func() (*http.Client, error) {
		client := endpoint.NewClient(localOnly && p.Proxy.Mode != "custom", p.Concurrency)
		if p.Proxy.Mode != "custom" {
			return client, nil
		}
		tr := client.Transport.(*http.Transport)
		proxy, err := url.Parse(p.Proxy.URL)
		if err != nil {
			return nil, invalid
		}
		if p.Proxy.Username != "" {
			proxy.User = url.UserPassword(p.Proxy.Username, p.Proxy.Password)
		}
		tr.Proxy = http.ProxyURL(proxy)
		tr.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
			if res.StatusCode == 407 {
				return errors.New("aiProxyAuth")
			}
			return nil
		}
		return client, nil
	})
}
func (p Provider) request(ctx context.Context, path string, body []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.Timeout)*time.Second)
	defer cancel()
	method := http.MethodPost
	if body == nil {
		method = http.MethodGet
	}
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, errors.New("aiTimeout")
			case <-time.After(time.Second << (attempt - 1)):
			}
		}
		release, err := p.acquire()
		if err != nil {
			return nil, err
		}
		data, status, err := p.send(ctx, method, path, body)
		release()
		if ctx.Err() != nil {
			return nil, errors.New("aiTimeout")
		}
		if attempt >= p.Retries || status != 429 && status != 502 && status != 503 && status != 504 {
			return data, err
		}
	}
}

func (p Provider) send(ctx context.Context, method, path string, body []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, p.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, invalid
	}
	req.Header.Set("Content-Type", "application/json")
	switch p.Protocol {
	case Anthropic:
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("x-api-key", p.APIKey)
	case Gemini:
		req.Header.Set("x-goog-api-key", p.APIKey)
	default:
		if p.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+p.APIKey)
		}
	}
	client, err := p.client(ctx)
	if err != nil {
		return nil, 0, err
	}
	if p.revision == 0 {
		defer client.CloseIdleConnections()
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, blocked) {
			return nil, 0, blocked
		}
		if p.Proxy.Mode == "custom" {
			if strings.Contains(err.Error(), "aiProxyAuth") || strings.Contains(err.Error(), "authentication failed") {
				return nil, 0, errors.New("aiProxyAuth")
			}
			return nil, 0, errors.New("aiProxyError")
		}
		return nil, 0, errors.New("aiNetwork")
	}
	defer resp.Body.Close()
	code := resp.StatusCode
	switch code {
	case 401, 403:
		return nil, code, errors.New("aiAuth")
	case 402:
		return nil, code, errors.New("aiQuota")
	case 404:
		return nil, code, errors.New("aiNotFound")
	case 407:
		return nil, code, errors.New("aiProxyAuth")
	case 429:
		return nil, code, throttled
	}
	if code < 200 || code >= 300 {
		return nil, code, errors.New("aiRejected")
	}
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return nil, code, errors.New("aiFormat")
	}
	return raw, code, nil
}
