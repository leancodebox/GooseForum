// wsmodel/client_methods.go
package wsmodel

import (
	"context"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func NewClient(userID uint64, conn *websocket.Conn) *Client {
	return &Client{
		UserID: userID,
		Conn:   conn,
		Send:   make(chan WSMessage, 64),
		Done:   make(chan struct{}),
		Subs:   make(map[int64]struct{}),
	}
}

func (c *Client) WritePump(ctx context.Context) {
	defer c.Conn.CloseNow()
	for {
		select {
		case msg := <-c.Send:
			writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := wsjson.Write(writeCtx, c.Conn, msg)
			cancel()
			if err != nil {
				return
			}
		case <-c.Done:
			return
		case <-ctx.Done():
			return
		}
	}
}

func (c *Client) ReadPump(ctx context.Context, hub *Hub, readTimeout time.Duration) {
	defer hub.Unregister(c)
	defer c.Conn.CloseNow()
	for {
		readCtx, cancel := context.WithTimeout(ctx, readTimeout)
		var msg ClientMsg
		err := wsjson.Read(readCtx, c.Conn, &msg)
		cancel()
		if err != nil {
			return
		}
		switch msg.Type {
		case "subscribe":
			if len(msg.TopicIDs) > 0 {
				hub.Subscribe(c, msg.TopicIDs)
			}
		case "unsubscribe":
			if len(msg.TopicIDs) > 0 {
				hub.Unsubscribe(c, msg.TopicIDs)
			}
		}
	}
}

func (c *Client) PingLoop(ctx context.Context, interval, timeout time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, timeout)
			err := c.Conn.Ping(pingCtx)
			cancel()
			if err != nil {
				_ = c.Conn.Close(websocket.StatusPolicyViolation, "ping timeout")
				return
			}
		case <-c.Done:
			return
		case <-ctx.Done():
			return
		}
	}
}