package iplocationservice

import (
	"strings"

	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func LookupRegion(ip string) (country, province, city string) {
	svc := hotdataserve.InitIP2Region()
	if svc == nil {
		return
	}
	region, err := svc.Search(ip)
	if err != nil || region == "" {
		return
	}
	parts := strings.Split(region, "|")
	if len(parts) < 4 {
		return
	}
	country, province, city = parts[0], parts[2], parts[3]
	if country == "0" {
		country = ""
	}
	if province == "0" {
		province = ""
	}
	if city == "0" {
		city = ""
	}
	return
}	