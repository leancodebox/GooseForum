# Shadow 后端扩展

在本目录新建 `local.go`，按需注册路由、命令或后台任务。沿用 `air` 和 `go build .`，无需配置开关。不要修改官方的 [entry.go](entry.go) 或 [app/shadow](../app/shadow/)。

```go
package shadow

import (
	"context"
	"log/slog"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/routegroup"
	"github.com/spf13/cobra"
)

func init() {
	RegisterRoutes(func(group *routegroup.Group) {
		group.Get("/ping", func(c fiber.Ctx) {
			c.Status(200).SendString("pong")
		})
	})
	RegisterCommand(&cobra.Command{
		Use: "ping",
		Run: func(cmd *cobra.Command, args []string) { cmd.Println("pong") },
	})
	OnStart(func(ctx context.Context) {
		slog.Info("local worker started")
		<-ctx.Done()
		slog.Info("local worker stopped")
	})
}
```

在仓库根目录运行 `go run . shadow ping`，或启动站点后访问 `GET /api/shadow/ping`。没有注册命令时不显示 `shadow` 子命令。

- 每个回调获得独立的 `/api/shadow` 路由组，继承全局中间件。组内 `Use` 不影响其他回调，但所有扩展共享路径前缀，建议按功能分组，不要用 `..` 跳出该前缀。
- 路由**默认允许匿名请求**。需要登录时使用 `middleware.SessionAuthCheck`，写操作按业务加上 `middleware.CheckWritableAccount` 和权限校验。
- 只在初始化时注册，不在 `init` 中访问数据库或启动任务。命令名和别名不能重复，`help` 保留；同一方法和路径不能重复注册。
- `OnStart` 仅在 `serve` 初始化成功后运行，每个实例、每个回调各启动一个 goroutine，不保证执行顺序。收到 `ctx.Done()` 后及时清理并返回；所有任务与 HTTP 服务共用 5 秒关服窗口。

## 代码组织

小功能可直接写在本目录的 `package shadow` 中。复杂功能可拆到 `shadow/local/` 等子包，在 `local.go` 中导入并注册，子目录不会自动加载。

主仓库只跟踪本目录的 `.gitignore`、`README.md` 和 `entry.go`。本地扩展仍会编入二进制，与论坛共享进程和 Go 依赖。只编译可信代码，发布纯官方版本请用干净检出。内部 Go API 不承诺跨版本兼容。
