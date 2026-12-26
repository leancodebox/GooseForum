package hotdataserve

import (
	"log/slog"
	"sync"

	"github.com/lionsoul2014/ip2region/binding/golang/service"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/closer"
)

var (
	ip2regionV4Path = preferences.GetString("IPLocation.V4path", "")
	ip2regionV6Path = preferences.GetString("IPLocation.V6path", "")
	ip2regionPool   = preferences.GetInt("IPLocation.Pool", 20)
)

var (
	ip2regionOnce sync.Once
	ip2regionSvc  *service.Ip2Region
)

func InitIP2Region() *service.Ip2Region {
	ip2regionOnce.Do(func() {
		v4Config, err := service.NewV4Config(
			service.VIndexCache,
			ip2regionV4Path,
			ip2regionPool,
		)
		if err != nil {
			slog.Error("ip2region v4 config failed", "path", ip2regionV4Path, "error", err)
			return
		}

		v6Config, err := service.NewV6Config(
			service.VIndexCache,
			ip2regionV6Path,
			ip2regionPool,
		)
		if err != nil {
			slog.Error("ip2region v6 config failed", "path", ip2regionV6Path, "error", err)
			return
		}

		ip2region, err := service.NewIp2Region(v4Config, v6Config)
		if err != nil {
			slog.Error("ip2region create service failed", "error", err)
			return
		}

		ip2regionSvc = ip2region
		closer.RegisterPriority(closer.PriorityCache, func() error {
			ip2region.Close()
			return nil
		})		
	})
	return ip2regionSvc
}