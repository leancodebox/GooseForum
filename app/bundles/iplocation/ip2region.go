package iplocation

import (
	"context"
	"encoding/binary"
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

type ip2region struct{ v4, v6 []byte }

func OpenXDB(v4, v6 []byte) (Provider, error) {
	if len(v4)+len(v6) == 0 || (len(v4) > 0 && !validXDB(v4, xdb.IPv4)) || (len(v6) > 0 && !validXDB(v6, xdb.IPv6)) {
		return nil, ErrDatabase
	}
	return &ip2region{v4, v6}, nil
}

// Check offsets before giving the buffer to the XDB binary searcher.
func validXDB(data []byte, want *xdb.Version) bool {
	const base = xdb.HeaderInfoLength + 65536*8
	h, err := xdb.LoadHeaderFromBuff(data)
	if err != nil {
		return false
	}
	v, err := xdb.VersionFromHeader(h)
	if err != nil || v != want || (h.Version == xdb.Structure30 && h.RuntimePtrBytes != 4) {
		return false
	}
	start, end, step := int(h.StartIndexPtr), int(h.EndIndexPtr), v.SegmentIndexSize
	if start < base || end < start || end > len(data)-step || (end-start)%step != 0 {
		return false
	}
	le := binary.LittleEndian
	found := false
	for i := xdb.HeaderInfoLength; i < base; i += 8 {
		lo, hi := int(le.Uint32(data[i:])), int(le.Uint32(data[i+4:]))
		if lo == 0 && hi == 0 {
			continue
		}
		// Public XDBs use EOF as the final vector's upper bound.
		if hi == len(data) && i == base-8 {
			hi = end
		}
		if lo < start || hi < lo || hi > end || (lo-start)%step != 0 || (hi-start)%step != 0 {
			return false
		}
		found = true
	}
	for i := start; i <= end; i += step {
		off := i + step - 6
		size, ptr := int(le.Uint16(data[off:])), int(le.Uint32(data[off+2:]))
		if size == 0 || size > 1024 || ptr < base || ptr > start-size {
			return false
		}
		value := data[ptr : ptr+size]
		if !utf8.Valid(value) || !validFields(string(value)) {
			return false
		}
	}
	return found
}

func validFields(s string) bool {
	n := strings.Count(s, "|")
	return n == 4 || n == 5
}

func (p *ip2region) Close() error { return nil }
func (p *ip2region) Lookup(ctx context.Context, ip netip.Addr) (*Location, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, v := p.v4, xdb.IPv4
	if ip.Is6() {
		data, v = p.v6, xdb.IPv6
	}
	if len(data) == 0 {
		return nil, nil
	}
	// Search mutates the searcher's IO counters. Only the immutable data is shared.
	s, err := xdb.NewWithBuffer(v, data)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	raw, err := s.Search(ip.AsSlice())
	if err != nil || raw == "" {
		return nil, err
	}
	return parseRegion(raw), nil
}

func parseRegion(raw string) *Location {
	f := strings.Split(raw, "|")
	for i, value := range f {
		f[i] = strings.TrimSpace(value)
		if f[i] == "0" {
			f[i] = ""
		}
	}
	l := &Location{}
	var region, city string
	switch len(f) {
	case 5: // Current public XDB: country | province | city | ISP | ISO alpha-2.
		l.Country, region, city, l.ISP, l.CountryCode = f[0], f[1], f[2], f[3], strings.ToUpper(f[4])
	case 6: // Custom: continent | country | province | city | district | ISP.
		l.Country, region, city, l.District, l.ISP = f[1], f[2], f[3], f[4], f[5]
	default:
		return nil
	}
	if region != "" {
		l.Region = map[string]string{"und": region}
	}
	if city != "" {
		l.City = map[string]string{"und": city}
	}
	if l.Country+l.CountryCode+region+city+l.ISP+l.District == "" {
		return nil
	}
	return l
}
