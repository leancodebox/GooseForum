package aiservice

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var blocked = errors.New("aiBlocked")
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

func resolve(ctx context.Context, host string, localOnly bool) ([]net.IPAddr, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("aiNetwork")
	}
	for _, a := range ips {
		ip := a.IP
		if ip.IsPrivate() || ip.IsLoopback() {
			continue
		}
		v4 := ip.To4()
		if localOnly || !ip.IsGlobalUnicast() || v4 != nil && v4[0] == 100 && v4[1]&192 == 64 {
			return nil, blocked
		}
	}
	return ips, nil
}

func (p Provider) client(ctx context.Context) (*http.Client, error) {
	target, err := url.Parse(p.BaseURL)
	if err != nil {
		return nil, invalid
	}
	// Plain HTTP model endpoints are only supported on local networks.
	localOnly := target.Scheme == "http"
	// A fresh transport intentionally has no ProxyFromEnvironment fallback.
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10}
	if p.Proxy.Mode == "custom" {
		proxy, err := url.Parse(p.Proxy.URL)
		if err != nil {
			return nil, invalid
		}
		if _, err = resolve(ctx, target.Hostname(), localOnly); err != nil {
			return nil, err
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
		localOnly = false // DialContext connects to the configured proxy.
	}
	// Resolve and dial the same IP. No second lookup by the underlying dialer.
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := resolve(ctx, host, localOnly)
		if err != nil {
			return nil, err
		}
		var dialer net.Dialer
		for _, ip := range ips {
			var conn net.Conn
			conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, err
	}
	return &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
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
