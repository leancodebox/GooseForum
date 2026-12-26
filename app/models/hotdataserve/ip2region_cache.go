package hotdataserve

import (
	"log/slog"
	"os"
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
		v4Config := buildV4Config()
		v6Config := buildV6Config()

		// 两者都不可用时，不创建服务
		if v4Config == nil && v6Config == nil {
			slog.Error("ip2region: both v4 and v6 configs unavailable, service disabled")
			return
		}

		ip2region, err := service.NewIp2Region(v4Config, v6Config)
		if err != nil {
			slog.Error("ip2region create service failed", "error", err)
			return
		}
		slog.Info("ip2region service initialized", "v4", v4Config != nil, "v6", v6Config != nil)

		ip2regionSvc = ip2region
		closer.RegisterPriority(closer.PriorityCache, func() error {
			ip2region.Close()
			return nil
		})
	})
	return ip2regionSvc
}

func buildV4Config() *service.Config {
	if ip2regionV4Path == "" {
		slog.Info("ip2region v4 path not configured, IPv4 lookup disabled")
		return nil
	}
	if _, err := os.Stat(ip2regionV4Path); err != nil {
		slog.Info("ip2region v4 xdb not found, IPv4 lookup disabled", "path", ip2regionV4Path)
		return nil
	}
	cfg, err := service.NewV4Config(service.VIndexCache, ip2regionV4Path, ip2regionPool)
	if err != nil {
		slog.Warn("ip2region v4 config failed, IPv4 lookup disabled", "path", ip2regionV4Path, "error", err)
		return nil
	}
	return cfg
}

func buildV6Config() *service.Config {
	if ip2regionV6Path == "" {
		slog.Info("ip2region v6 path not configured, IPv6 lookup disabled")
		return nil
	}
	if _, err := os.Stat(ip2regionV6Path); err != nil {
		slog.Info("ip2region v6 xdb not found, IPv6 lookup disabled", "path", ip2regionV6Path)
		return nil
	}
	cfg, err := service.NewV6Config(service.VIndexCache, ip2regionV6Path, ip2regionPool)
	if err != nil {
		slog.Warn("ip2region v6 config failed, IPv6 lookup disabled", "path", ip2regionV6Path, "error", err)
		return nil
	}
	return cfg
}