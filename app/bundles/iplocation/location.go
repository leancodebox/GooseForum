package iplocation

import (
	"context"
	"errors"
	"net/netip"
)

var ErrDatabase = errors.New("invalid IP location database")

type Location struct {
	CountryCode  string            `json:"countryCode,omitempty"`
	Country      string            `json:"country,omitempty"`
	Region       map[string]string `json:"region,omitempty"`
	City         map[string]string `json:"city,omitempty"`
	District     string            `json:"district,omitempty"`
	ISP          string            `json:"isp,omitempty"`
	ASN          uint32            `json:"asn,omitempty"`
	Organization string            `json:"organization,omitempty"`
}

type Provider interface {
	Lookup(context.Context, netip.Addr) (*Location, error)
	Close() error
}

var excluded = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001:db8::/32"),
}

func PublicIP(raw string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(raw)
	if err != nil || addr.Zone() != "" {
		return netip.Addr{}, false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return netip.Addr{}, false
	}
	for _, prefix := range excluded {
		if prefix.Contains(addr) {
			return netip.Addr{}, false
		}
	}
	return addr, true
}
