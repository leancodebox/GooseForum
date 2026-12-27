package iplocation

import (
	"context"
	"net/netip"

	"github.com/oschwald/maxminddb-golang/v2"
)

type maxMind struct{ city, network *maxminddb.Reader }

func OpenMaxMind(city, network []byte) (Provider, error) {
	p := &maxMind{}
	for i, data := range [][]byte{city, network} {
		if i == 1 && len(data) == 0 {
			continue
		}
		reader, err := maxminddb.OpenBytes(data)
		if err != nil {
			p.Close()
			return nil, ErrDatabase
		}
		kind := reader.Metadata.DatabaseType
		if i == 0 {
			p.city = reader
		} else {
			p.network = reader
		}
		if (i == 0 && kind != "GeoLite2-City" && kind != "GeoIP2-City") || (i == 1 && kind != "GeoLite2-ASN" && kind != "GeoIP2-ASN" && kind != "GeoIP2-ISP") || reader.Verify() != nil {
			p.Close()
			return nil, ErrDatabase
		}
	}
	return p, nil
}

func (p *maxMind) Close() error {
	if p.network != nil {
		p.network.Close()
	}
	if p.city != nil {
		return p.city.Close()
	}
	return nil
}

type namedPlace struct {
	Names map[string]string `maxminddb:"names"`
}

func (p *maxMind) Lookup(ctx context.Context, ip netip.Addr) (*Location, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var city struct {
		Country struct {
			Code string `maxminddb:"iso_code"`
		} `maxminddb:"country"`
		Subdivisions []namedPlace `maxminddb:"subdivisions"`
		City         namedPlace   `maxminddb:"city"`
	}
	if err := p.city.Lookup(ip).Decode(&city); err != nil {
		return nil, err
	}
	loc := &Location{CountryCode: city.Country.Code, City: city.City.Names}
	if len(city.Subdivisions) > 0 {
		loc.Region = city.Subdivisions[0].Names
	}
	if p.network != nil {
		var net struct {
			ASN uint32 `maxminddb:"autonomous_system_number"`
			Org string `maxminddb:"autonomous_system_organization"`
			ISP string `maxminddb:"isp"`
		}
		if err := p.network.Lookup(ip).Decode(&net); err != nil {
			return nil, err
		}
		loc.ASN, loc.Organization, loc.ISP = net.ASN, net.Org, net.ISP
	}
	if loc.CountryCode == "" && len(loc.Region)+len(loc.City) == 0 && loc.ASN == 0 && loc.ISP == "" && loc.Organization == "" {
		return nil, nil
	}
	return loc, nil
}
