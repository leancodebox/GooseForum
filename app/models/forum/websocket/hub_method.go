// wsmodel/hub_methods.go
package wsmodel

import (
	"context"
	"log/slog"
	"sync"

	"github.com/coder/websocket"
)

func NewHub() *Hub {
	return &Hub{
		Clients: make(map[*Client]struct{}),
		ByTopic: make(map[int64]map[*Client]struct{}),
	}
}

func (h *Hub) Register(c *Client) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	h.Clients[c] = struct{}{}
}

func (h *Hub) Unregister(c *Client) {
	h.Mu.Lock()
	if _, ok := h.Clients[c]; !ok {
		h.Mu.Unlock()
		return
	}
	delete(h.Clients, c)
	h.Mu.Unlock()

	c.SubsMu.RLock()
	topics := make([]int64, 0, len(c.Subs))
	for id := range c.Subs {
		topics = append(topics, id)
	}
	c.SubsMu.RUnlock()

	h.Mu.Lock()
	for _, id := range topics {
		if set, ok := h.ByTopic[id]; ok {
			delete(set, c)
			if len(set) == 0 {
				delete(h.ByTopic, id)
			}
		}
	}
	h.Mu.Unlock()

	c.Once.Do(func() { close(c.Done) })
}

func (h *Hub) Subscribe(c *Client, ids []int64) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	c.SubsMu.Lock()
	defer c.SubsMu.Unlock()
	for _, id := range ids {
		if _, exists := c.Subs[id]; exists {
			continue
		}
		c.Subs[id] = struct{}{}
		set, ok := h.ByTopic[id]
		if !ok {
			set = make(map[*Client]struct{})
			h.ByTopic[id] = set
		}
		set[c] = struct{}{}
	}
}

func (h *Hub) Unsubscribe(c *Client, ids []int64) {
	h.Mu.Lock()
	defer h.Mu.Unlock()
	c.SubsMu.Lock()
	defer c.SubsMu.Unlock()
	for _, id := range ids {
		if _, exists := c.Subs[id]; !exists {
			continue
		}
		delete(c.Subs, id)
		if set, ok := h.ByTopic[id]; ok {
			delete(set, c)
			if len(set) == 0 {
				delete(h.ByTopic, id)
			}
		}
	}
}

func (h *Hub) BroadcastToTopic(topicID int64, msg WSMessage, excludeUserID uint64) {
	h.Mu.RLock()
	set := h.ByTopic[topicID]
	clients := make([]*Client, 0, len(set))
	for c := range set {
		clients = append(clients, c)
	}
	h.Mu.RUnlock()
	if len(clients) == 0 {
		return
	}
	var kick []*Client
	for _, c := range clients {
		if excludeUserID != 0 && c.UserID == excludeUserID {
			continue
		}
		select {
		case c.Send <- msg:
		default:
			kick = append(kick, c)
		}
	}
	for _, c := range kick {
		h.Unregister(c)
		_ = c.Conn.Close(websocket.StatusPolicyViolation, "send buffer full")
	}
}

func (h *Hub) Shutdown(ctx context.Context) {
	h.Mu.Lock()
	clients := make([]*Client, 0, len(h.Clients))
	for c := range h.Clients {
		clients = append(clients, c)
	}
	h.Mu.Unlock()
	slog.Info("Shutting down WebSocket hub", "clientCount", len(clients))
	var wg sync.WaitGroup
	for _, c := range clients {
		wg.Add(1)
		go func(c *Client) {
			defer wg.Done()
			c.Once.Do(func() { close(c.Done) })
			if err := c.Conn.Close(websocket.StatusGoingAway, "server shutting down"); err != nil {
				slog.Error("Close WebSocket connection error", "err", err)
			}
		}(c)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		slog.Info("All WebSocket connections closed gracefully")
	case <-ctx.Done():
		slog.Info("Timeout reached while waiting for WebSocket connections to close")
	}
}