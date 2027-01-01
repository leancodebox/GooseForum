package component

import (
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func GetBaseUri(c fiber.Ctx) string {
	scheme := "https"
	if strings.HasPrefix(c.Get("Host"), "localhost") {
		scheme = "http"
	}
	host := fmt.Sprintf("%s://%s", scheme, c.Get("Host"))
	return preferences.Get("server.url", host)
}
