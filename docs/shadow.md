# Shadow 后端扩展

在 `shadow/local.go` 中用 Go 的 `init` 注册新路由和命令，不改官方文件。沿用 `air`、`go build .`，无需配置开关。扩展与论坛同进程运行，只编译可信代码；内部 Go API 不承诺跨版本兼容。

```go
package shadow

import (
    "github.com/gin-gonic/gin"
    "github.com/spf13/cobra"
)

func init() {
    RegisterRoutes(func(group *gin.RouterGroup) {
        group.GET("/ping", func(c *gin.Context) {
            c.String(200, "pong")
        })
    })
    RegisterCommand(&cobra.Command{
        Use: "ping",
        Run: func(cmd *cobra.Command, args []string) { cmd.Println("pong") },
    })
}
```

在仓库根目录运行 `go run . shadow ping`，或启动站点后访问 `GET /api/shadow/ping`。没有注册命令时不显示 `shadow` 子命令。

- 每个回调获得独立的 `/api/shadow` 路由组，继承全局中间件。组内 `Use` 不影响其他回调，但所有扩展共享路径前缀，建议按功能分组，不要用 `..` 跳出该前缀。
- 路由**默认允许匿名请求**。需要登录时使用 `middleware.SessionAuthCheck`，写操作按业务加上 `middleware.CheckWritableAccount` 和权限校验。
- 只在初始化时注册，不在 `init` 中访问数据库或启动任务。命令名和别名不能重复，`help` 保留；同一方法和路径不能重复注册。
- 除 `register.go` 和 `register_test.go` 外，`shadow/` 下的文件由主仓库忽略，但仍参与本地构建。可把独立仓库放在 `shadow/local/`，由 `shadow/local.go` 导入并注册。发布纯官方版本请用干净检出。
