package routes

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/leancodebox/GooseForum/app/http/controllers/agent"
	"github.com/leancodebox/GooseForum/app/http/middleware"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
)

func Register(app *fiber.App, stopEventPolls <-chan struct{}) {
	// 基础中间件
	app.Use(middleware.Recovery())
	// Site bundles use http.ServeContent for ranged and conditional requests.
	app.Add([]string{fiber.MethodGet, fiber.MethodHead}, "/site-assets/*", adaptor.HTTPHandler(&sitebundle.Site))
	app.Use(middleware.SiteMaintenance)
	app.Use(middleware.SiteInfo)
	// 访问日志中间件
	app.Use(middleware.AccessLog)

	siteInfoRoute(app)
	registerDefaultOIDCProvider(app)
	// 接口
	apiRoute(app, stopEventPolls)
	agent.New().Register(app)
	// 文件
	fileServer(app)
	// view
	viewRoute(app)
	// 资源
	assetRoutes(app)
}
