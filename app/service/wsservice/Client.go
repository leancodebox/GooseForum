package wsservice

import (
	"context"
	"time"

	wsmodel "github.com/leancodebox/GooseForum/app/models/forum/websocket"
)

var (
	PingInterval = 30 * time.Second
	PingTimeout  = 10 * time.Second
	PongTimeout  = 60 * time.Second
)

// ServeClient 启动 client 的读写/ping goroutine，阻塞直到连接断开。
// 返回的 cancel 供 handler defer，用于兜底关闭 ctx。
func ServeClient(h *wsmodel.Hub, c *wsmodel.Client) (cancel func()) {
	ctx, cancelFn := context.WithCancel(context.Background())
	h.Register(c)
	go c.WritePump(ctx)
	go c.PingLoop(ctx, PingInterval, PingTimeout)
	c.ReadPump(ctx, h, PongTimeout) // 同步：阻塞到连接结束
	return cancelFn
}