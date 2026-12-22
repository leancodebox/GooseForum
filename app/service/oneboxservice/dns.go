package oneboxservice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"time"
)

var fakeIPRange = netip.MustParsePrefix("198.18.0.0/15")

// Opt in per hostname. Never override mixed, private or loopback responses.
func useFallbackDNS(host string, ips []netip.Addr, hosts []string) bool {
	if len(ips) == 0 || !slices.Contains(hosts, host) {
		return false
	}
	for _, ip := range ips {
		if !fakeIPRange.Contains(ip) {
			return false
		}
	}
	return true
}

var dnsClient = &http.Client{
	Transport:     &http.Transport{MaxResponseHeaderBytes: 16 << 10},
	Timeout:       3 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Only the hostname goes to the fixed resolver. dialValidated still checks
// the entire answer and verifies the site's TLS certificate by its original name.
func resolvePublicA(ctx context.Context, host string) ([]netip.Addr, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://dns.google/resolve?name="+url.QueryEscape(host)+"&type=A", nil)
	if err != nil {
		return nil, err
	}
	res, err := dnsClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var answer struct {
		Status int
		Answer []struct {
			Type int
			Data string
		}
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&answer) != nil || answer.Status != 0 {
		return nil, errors.New("onebox fallback DNS failed")
	}
	var ips []netip.Addr
	for _, record := range answer.Answer {
		if record.Type != 1 {
			continue
		}
		ip, err := netip.ParseAddr(record.Data)
		if err != nil || !ip.Is4() {
			return nil, errNonPublic
		}
		ips = append(ips, ip)
	}
	return ips, nil
}
