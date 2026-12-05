package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers"
	"github.com/leancodebox/GooseForum/app/http/middleware"
)

func RegisterByGin(ginApp *gin.Engine) {
	// 基础中间件
	ginApp.Use(middleware.Recovery())
	ginApp.Use(middleware.SiteMaintenance)
	// 预加载中间件
    ginApp.Use(middleware.PreloadMiddleware)
	ginApp.Use(middleware.SiteInfo)
	// 访问日志中间件
	ginApp.Use(middleware.AccessLog)

	siteInfoRoute(ginApp)
	registerDefaultOIDCProvider(ginApp)
	// 接口
	apiRoute(ginApp)
	websocketRoute(ginApp)
	agentRoute(ginApp)
	// 文件
	fileServer(ginApp)
	// view
	viewRoute(ginApp)
	// 资源
	assertRouter(ginApp)

	ginApp.NoRoute(controllers.NotFound)

}
