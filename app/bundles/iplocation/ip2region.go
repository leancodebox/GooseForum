package iplocation

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

type XDB struct {
	v4, v6   []byte
	fields   []string
	mismatch bool
}

var ErrXDBColumns = errors.New("XDB column count does not match mapping")

var officialFields = []string{"country", "region", "city", "isp", "countryCode"}
var geoCNFields = []string{"ignore", "country", "region", "city", "district", "isp", "asn"}

// ip2region IPv4 Pro: columns 7–13 and 15–17 have no Location equivalent.
var proFields = []string{
	"ignore", "country", "region", "city", "district", "isp",
	"ignore", "ignore", "ignore", "ignore", "ignore", "ignore", "ignore",
	"asn", "ignore", "ignore", "ignore", "countryCode",
}

func mapping(format string, custom []string) ([]string, error) {
	switch format {
	case "", "legacy":
		return nil, nil // Previously accepted both five and six columns.
	case "official":
		return officialFields, nil
	case "pro":
		return proFields, nil
	case "geocn":
		return geoCNFields, nil
	case "custom":
		if len(custom) == 0 || len(custom) > 32 {
			return nil, ErrDatabase
		}
		seen := map[string]bool{}
		for _, field := range custom {
			switch field {
			case "ignore":
				continue
			case "country", "region", "city", "isp", "countryCode", "district", "asn", "organization":
				if seen[field] {
					return nil, ErrDatabase
				}
				seen[field] = true
			default:
				return nil, ErrDatabase
			}
		}
		if len(seen) > 0 {
			return custom, nil
		}
	}
	return nil, ErrDatabase
}

func OpenXDB(v4, v6 []byte) (Provider, error) {
	return OpenMappedXDB(v4, v6, "", nil, false)
}

func OpenMappedXDB(v4, v6 []byte, format string, custom []string, preview bool) (*XDB, error) {
	fields, err := mapping(format, custom)
	if err != nil || len(v4)+len(v6) == 0 {
		return nil, ErrDatabase
	}
	p := &XDB{v4: v4, v6: v6, fields: fields}
	if (len(v4) > 0 && !p.validXDB(v4, xdb.IPv4)) || (len(v6) > 0 && !p.validXDB(v6, xdb.IPv6)) {
		return nil, ErrDatabase
	}
	if p.mismatch && !preview {
		return nil, ErrXDBColumns
	}
	return p, nil
}

func (p *XDB) matches(n int) bool {
	if p.fields == nil {
		return n == 5 || n == 6
	}
	return n == len(p.fields)
}

// Check offsets before giving the buffer to the XDB binary searcher.
func (p *XDB) validXDB(data []byte, want *xdb.Version) bool {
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
		if !utf8.Valid(value) {
			return false
		}
		if !p.matches(bytes.Count(value, []byte("|")) + 1) {
			p.mismatch = true
		}
	}
	return found
}

type XDBPreview struct {
	Raw      string    `json:"raw"`
	Location *Location `json:"location"`
	Mismatch bool      `json:"mismatch"`
}

func (p *XDB) Close() error { return nil }

func (p *XDB) Lookup(ctx context.Context, ip netip.Addr) (*Location, error) {
	result, err := p.Preview(ctx, ip)
	return result.Location, err
}

func (p *XDB) Preview(ctx context.Context, ip netip.Addr) (XDBPreview, error) {
	result := XDBPreview{Mismatch: p.mismatch}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	data, v := p.v4, xdb.IPv4
	if ip.Is6() {
		data, v = p.v6, xdb.IPv6
	}
	if len(data) == 0 {
		return result, nil
	}
	// Search mutates the searcher's IO counters. Only the immutable data is shared.
	s, err := xdb.NewWithBuffer(v, data)
	if err != nil {
		return result, err
	}
	defer s.Close()
	raw, err := s.Search(ip.AsSlice())
	if err != nil || raw == "" {
		return result, err
	}

	result.Raw = raw
	if !p.mismatch {
		result.Location = p.parseRegion(raw)
	}
	return result, nil
}

func (p *XDB) parseRegion(raw string) *Location {
	f := strings.Split(raw, "|")
	if !p.matches(len(f)) {
		return nil
	}
	fields := p.fields
	if fields == nil {
		fields = officialFields
		if len(f) == 6 {
			fields = geoCNFields[:6]
		}
	}
	l := &Location{}
	for i, field := range fields {
		value := strings.TrimSpace(f[i])
		if value == "" || value == "0" {
			continue
		}
		switch field {
		case "country":
			l.Country = value
		case "countryCode":
			l.CountryCode = strings.ToUpper(value)
		case "region":
			l.Region = map[string]string{"und": value}
		case "city":
			l.City = map[string]string{"und": value}
		case "district":
			l.District = value
		case "isp":
			l.ISP = value
		case "organization":
			l.Organization = value
		case "asn":
			n, err := strconv.ParseUint(strings.TrimPrefix(strings.ToUpper(value), "AS"), 10, 32)
			if err == nil {
				l.ASN = uint32(n)
			}
		}
	}
	if l.Country+l.CountryCode+l.ISP+l.District+l.Organization == "" && l.Region == nil && l.City == nil && l.ASN == 0 {
		return nil
	}
	return l
}
