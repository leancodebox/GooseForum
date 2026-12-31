package iplocation

import (
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestAddresses(t *testing.T) {
	for _, ip := range []string{"", "invalid", "100.100.1.2", "127.0.0.1", "192.168.1.1", "::ffff:10.1.1.1", "fe80::1", "::1", "2001:db8::1", "203.0.113.1"} {
		if _, ok := PublicIP(ip); ok {
			t.Fatalf("accepted %s", ip)
		}
	}
	if ip, ok := PublicIP("::ffff:8.8.8.8"); !ok || !ip.Is4() {
		t.Fatal(ip)
	}
}

func TestRegionFormats(t *testing.T) {
	parseRegion := (&XDB{}).parseRegion
	a := parseRegion("中国|广东省|广州市|中国电信|CN")
	if a.CountryCode != "CN" || a.City["und"] != "广州市" || a.ISP != "中国电信" {
		t.Fatal(a)
	}
	b := parseRegion("亚洲|中国|广东省|中山市|西区街道|移动")
	if b.District != "西区街道" || b.ISP != "移动" {
		t.Fatal(b)
	}
	if parseRegion("0|0|0|0|0") != nil || parseRegion("broken") != nil {
		t.Fatal("invalid result")
	}
}

func TestBadDatabase(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("bad"), make([]byte, 1024*1024)} {
		if _, err := OpenXDB(data, nil); err == nil {
			t.Fatal("accepted invalid XDB")
		}
		if _, err := OpenMaxMind(data, nil); err == nil {
			t.Fatal("accepted invalid MMDB")
		}
	}
}

func TestOfflineFiles(t *testing.T) {
	dir := os.Getenv("GOOSEFORUM_TEST_IPLOCATION")
	if dir == "" {
		t.Skip("provide the ip2region public XDBs and MaxMind test databases")
	}
	load := func(name string) []byte {
		b, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	v4, v6 := load("ip2region_v4.xdb"), load("ip2region_v6.xdb")
	if _, err := OpenXDB(v6, v4); err == nil {
		t.Fatal("wrong family")
	}
	db, err := OpenXDB(v4, v6)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var wg sync.WaitGroup
	for _, addr := range []string{"1.0.1.1", "2001:4860:4860::8888", "8.8.8.8"} {
		wg.Go(func() {
			loc, e := db.Lookup(t.Context(), netip.MustParseAddr(addr))
			if e != nil || loc == nil || loc.CountryCode == "" {
				t.Errorf("%s: %v %v", addr, loc, e)
			}
		})
	}
	wg.Wait()
	mm, err := OpenMaxMind(load("GeoIP2-City-Test.mmdb"), load("GeoLite2-ASN-Test.mmdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer mm.Close()
	loc, err := mm.Lookup(t.Context(), netip.MustParseAddr("81.2.69.142"))
	if err != nil || loc == nil || loc.CountryCode != "GB" || loc.City["en"] != "London" {
		t.Fatalf("MMDB: %+v %v", loc, err)
	}
}

func TestXDBMapping(t *testing.T) {
	for _, fields := range [][]string{nil, {"ignore"}, {"country", "country"}, {"unknown"}, make([]string, 33)} {
		if _, err := mapping("custom", fields); err == nil {
			t.Fatal(fields)
		}
	}
	fields, err := mapping("custom", []string{"asn", "ignore", "countryCode", "city", "ignore"})
	if err != nil {
		t.Fatal(err)
	}
	db := &XDB{fields: fields}
	loc := db.parseRegion("as15169|unused|us|Mountain View|other")
	if loc == nil || loc.ASN != 15169 || loc.CountryCode != "US" || loc.City["und"] != "Mountain View" {
		t.Fatal(loc)
	}
	if db.parseRegion("AS4294967296||||") != nil || db.parseRegion("AS12|US") != nil {
		t.Fatal("invalid ASN or field count")
	}
}
