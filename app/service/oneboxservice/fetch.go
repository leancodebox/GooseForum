package oneboxservice

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
	"golang.org/x/net/proxy"
)

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

func publicAddresses(ips []netip.Addr) bool {
	for _, ip := range ips {
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is4In6() || (ip.Is6() && ip.As16()[0]>>5 != 1) {
			return false
		}
		for _, prefix := range reserved {
			if prefix.Contains(ip) {
				return false
			}
		}
	}
	return len(ips) > 0
}

var errNonPublic = errors.New("non-public preview destination")

func requestFailure(err error) string {
	if errors.Is(err, errNonPublic) {
		return "non-public DNS address"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return "network error"
}

// Pin each TLS attempt to a validated IP, verifying the original URL hostname.
func dialPublicTLS(ctx context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errors.New("invalid preview destination")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host+".")
	if err != nil {
		return nil, err
	}
	if useFallbackDNS(host, ips, preferences.GetStringSlice("onebox.fake_ip_google_dns_hosts")) {
		ips, err = resolvePublicA(ctx, host)
		if err != nil {
			return nil, err
		}
	}
	config := &tls.Config{ServerName: host}
	if addr := strings.TrimSpace(preferences.Get("onebox.socks5_proxy", "")); addr != "" {
		return dialValidated(ctx, network, port, ips, func(ctx context.Context, network, address string) (net.Conn, error) {
			return dialProxyTLS(ctx, addr, network, address, config)
		})
	}
	dialer := tls.Dialer{Config: config}
	return dialValidated(ctx, network, port, ips, dialer.DialContext)
}

// DNS is always resolved and checked locally. The proxy only receives a pinned IP.
func dialProxyTLS(ctx context.Context, addr, network, address string, config *tls.Config) (net.Conn, error) {
	d, err := proxy.SOCKS5("tcp", addr, nil, &net.Dialer{})
	if err != nil {
		return nil, err
	}
	dialer, ok := d.(proxy.ContextDialer)
	if !ok {
		return nil, errors.New("onebox proxy missing context support")
	}
	conn, err := dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	secure := tls.Client(conn, config)
	if err := secure.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return secure, nil
}

func dialValidated(ctx context.Context, network, port string, ips []netip.Addr, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if !publicAddresses(ips) {
		return nil, errNonPublic
	}
	// A stalled route must not consume the whole dial budget before fallback.
	for i, ip := range ips {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		addr := net.JoinHostPort(ip.String(), port)
		if i+1 == len(ips) {
			return dial(ctx, network, addr)
		}
		attempt, cancel := context.WithTimeout(ctx, 1250*time.Millisecond)
		conn, err := dial(attempt, network, addr)
		cancel()
		if err == nil {
			return conn, nil
		}
	}
	return nil, errNonPublic
}

var client = &http.Client{
	Transport: &budgetTransport{base: &http.Transport{DialTLSContext: dialPublicTLS, MaxResponseHeaderBytes: 32 << 10, DisableKeepAlives: true}},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || settings().target(req.URL.String()) == nil {
			return errRedirect
		}
		req.Header.Del("Referer")
		return nil
	},
}

func request(req *http.Request) (*http.Response, error) {
	c := *client
	c.Timeout = time.Duration(hotdataserve.GetOneboxLimits().RequestSeconds) * time.Second
	return c.Do(req)
}

var errRedirect = errors.New("onebox redirect rejected")

type pageMetadata struct {
	title, description, cover, embed string
}

func fetch(ctx context.Context, u *url.URL) (pageMetadata, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return pageMetadata{}, "oneboxUnavailable"
	}
	req.Header.Set("User-Agent", "GooseForum-Onebox/1.0")
	res, err := request(req)
	if err != nil {
		slog.Debug("onebox request failed", "host", u.Hostname(), "cause", requestFailure(err))
		switch {
		case errors.Is(err, errBusy):
			return pageMetadata{}, "oneboxBusy"
		case errors.Is(err, context.DeadlineExceeded):
			return pageMetadata{}, "oneboxTimeout"
		case errors.Is(err, errRedirect), errors.Is(err, errNonPublic):
			return pageMetadata{}, "oneboxPolicy"
		default:
			return pageMetadata{}, "oneboxNetwork"
		}
	}
	defer res.Body.Close()
	ct := res.Header.Get("Content-Type")
	media, _, _ := mime.ParseMediaType(ct)
	if res.StatusCode != http.StatusOK || media != "text/html" {
		slog.Debug("onebox response rejected", "host", u.Hostname(), "status", res.StatusCode)
		if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 429 {
			return pageMetadata{}, "oneboxDenied"
		}
		return pageMetadata{}, "oneboxUnavailable"
	}
	r, err := charset.NewReader(io.LimitReader(res.Body, 2<<20), ct)
	if err != nil {
		return pageMetadata{}, "oneboxUnavailable"
	}
	m := metadata(r)
	base := u
	if res.Request != nil {
		base = res.Request.URL
	}
	if ref, err := base.Parse(m.cover); err == nil && m.cover != "" {
		m.cover = ref.String()
	}
	m.complete(ctx, base)
	if m.title == "" {
		return pageMetadata{}, "oneboxUnavailable"
	}
	return m, ""
}

func clean(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	runes := []rune(s)
	return string(runes[:min(limit, len(runes))])
}

func metadata(r io.Reader) pageMetadata {
	z := html.NewTokenizer(r)
	var ogTitle, ogDesc, title, desc, cover string
	var twitter pageMetadata
	var inTitle bool
	for {
		typ := z.Next()
		t := z.Token()
		if typ == html.ErrorToken || typ == html.EndTagToken && t.DataAtom == atom.Head || typ == html.StartTagToken && t.DataAtom == atom.Body {
			break
		}
		switch typ {
		case html.TextToken:
			if inTitle && title == "" {
				title = t.Data
			}
		case html.EndTagToken:
			if t.DataAtom == atom.Title {
				inTitle = false
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			if t.DataAtom == atom.Title {
				inTitle = true
			}
			if t.DataAtom == atom.Link && twitter.embed == "" {
				n := &html.Node{Attr: t.Attr}
				media, _, _ := mime.ParseMediaType(attr(n, "type"))
				if media == "application/json+oembed" && strings.EqualFold(attr(n, "rel"), "alternate") {
					twitter.embed = attr(n, "href")
				}
			}
			if t.DataAtom != atom.Meta {
				continue
			}
			var key, content string
			for _, a := range t.Attr {
				switch a.Key {
				case "property", "name":
					key = strings.ToLower(a.Val)
				case "content":
					content = a.Val
				}
			}
			switch key {
			case "twitter:title":
				twitter.title = content
			case "twitter:description":
				twitter.description = content
			case "twitter:image", "twitter:image:src":
				twitter.cover = content
			case "og:image", "og:image:url", "og:image:secure_url":
				if cover == "" {
					cover = strings.TrimSpace(content)
				}
			case "og:title":
				ogTitle = content
			case "og:description":
				ogDesc = content
			case "description":
				desc = content
			}
		}
	}
	if strings.TrimSpace(twitter.title) != "" {
		title = twitter.title
	}
	if strings.TrimSpace(twitter.description) != "" {
		desc = twitter.description
	}
	if cover == "" {
		cover = strings.TrimSpace(twitter.cover)
	}
	if strings.TrimSpace(ogTitle) != "" {
		title = ogTitle
	}
	if strings.TrimSpace(ogDesc) != "" {
		desc = ogDesc
	}
	title, desc = clean(title, 160), clean(desc, 320)
	if title == "" || title == desc {
		desc = ""
	}
	return pageMetadata{title, desc, cover, twitter.embed}
}
