# Shadow 后端扩展

在本目录新建 `local.go`，按需注册路由、命令、事件处理器或后台任务。沿用 `air` 和 `go build .`，无需配置开关。不要修改官方的 [entry.go](entry.go) 或 [app/shadow](../app/shadow/)。

```go
package shadow

import (
	"context"
	"log/slog"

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

## 订阅和发布事件

在 `init` 中用 `OnEvent` 订阅[论坛事件](../app/service/eventhandlers/handlers.go)。回调的第二个参数决定订阅的事件类型。例如，在本目录新建 `events.go`，记录已发布的主题 ID。

```go
package shadow

import (
	"context"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/service/eventhandlers"
)

func init() {
	OnEvent("audit.topic", func(ctx context.Context, event *eventhandlers.TopicPublishedEvent) error {
		id, _, _ := event.Subject()
		slog.InfoContext(ctx, "主题已发布", "topic_id", id)
		return nil
	})
}
```

- 同一事件可注册多个处理器。名称在 Shadow 内必须唯一，系统自动添加 `shadow.` 前缀，与内置处理器区分。
- 自定义事件使用带导出字段的结构体，按 JSON 序列化。定义 `type LocalEvent struct{ ID uint64 }` 后，订阅 `*LocalEvent`，在路由、命令或后台任务中调用 `PublishEvent(ctx, &LocalEvent{ID: 42})`。请在运行时发布，避免在 `init` 中发布。
- `serve` 和 CLI 共用进程内异步总线。发布成功仅表示总线接受了事件，短命令退出时处理可能尚未完成。事件不持久化，也不跨实例广播。
- 回调可能并发执行，顺序不保证。返回错误会触发最多 3 次重试，请保证副作用幂等。Shadow 回调发生 panic 时记录日志并结束该次处理。

## 代码组织

小功能可直接写在本目录的 `package shadow` 中。复杂功能可拆到 `shadow/local/` 等子包，在 `local.go` 中导入并注册，子目录不会自动加载。

主仓库只跟踪本目录的 `.gitignore`、`README.md` 和 `entry.go`。本地扩展仍会编入二进制，与论坛共享进程和 Go 依赖。只编译可信代码，发布纯官方版本请用干净检出。内部 Go API 不承诺跨版本兼容。
