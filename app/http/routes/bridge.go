package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers"
	"github.com/leancodebox/GooseForum/app/http/middleware"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
)

func RegisterByGin(ginApp *gin.Engine, stopEventPolls <-chan struct{}) {
	// 基础中间件
	ginApp.Use(middleware.Recovery())
	ginApp.GET("/site-assets/*file", gin.WrapH(&sitebundle.Site))
	ginApp.HEAD("/site-assets/*file", gin.WrapH(&sitebundle.Site))
	ginApp.Use(middleware.SiteMaintenance)
	ginApp.Use(middleware.SiteInfo)
	// 访问日志中间件
	ginApp.Use(middleware.AccessLog)

	siteInfoRoute(ginApp)
	registerDefaultOIDCProvider(ginApp)
	// 接口
	apiRoute(ginApp, stopEventPolls)
	agentRoute(ginApp)
	// 文件
	fileServer(ginApp)
	// 预加载中间件
    ginApp.Use(middleware.PreloadMiddleware)	
	// view
	viewRoute(ginApp)
	// 资源
	assertRouter(ginApp)

	ginApp.NoRoute(controllers.NotFound)

}
