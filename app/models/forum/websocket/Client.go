package wsmodel 

import(
	"sync"

	"github.com/coder/websocket"
)

type Client struct {
	UserID uint64
	Conn   *websocket.Conn
	Send   chan WSMessage
	Done   chan struct{}
	Once   sync.Once
	Subs   map[int64]struct{}
	SubsMu sync.RWMutex
}