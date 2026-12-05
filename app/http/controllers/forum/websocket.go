package forum

import (
	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	wsmodel "github.com/leancodebox/GooseForum/app/models/forum/websocket"
	"github.com/leancodebox/GooseForum/app/service/wsservice"
)

func HandleWS(hub *wsmodel.Hub, c *gin.Context, getUserID func(*gin.Context) uint64) {
	userID := getUserID(c) // uint64

	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
		OriginPatterns: preferences.GetStringSlice("websocket.allowed_origins"),
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(32 * 1024)

	client := wsmodel.NewClient(userID, conn)
	cancel := wsservice.ServeClient(hub, client)
	defer cancel()
}