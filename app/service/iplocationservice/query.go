package iplocationservice

import (
	"strings"

	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func LookupRegion(ip string) (continent, country, province, city, district, isp string) {
	svc := hotdataserve.InitIP2Region()
	if svc == nil {
		return
	}
	region, err := svc.Search(ip)
	if err != nil || region == "" {
		return
	}
	parts := strings.Split(region, "|")
	if len(parts) < 6 {
		return
	}
	continent, country, province, city, district, isp = parts[0], parts[1], parts[2], parts[3], parts[4], parts[5]
	if continent == "0" {
		continent = ""
	}
	if country == "0" {
		country = ""
	}
	if province == "0" {
		province = ""
	}
	if city == "0" {
		city = ""
	}
	if district == "0" {
		district = ""
	}
	if isp == "0" {
		isp = ""
	}
	return
}