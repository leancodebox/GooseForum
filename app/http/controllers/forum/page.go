package forum

import (
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/page"
)

// Page describes a controller's view. Only page.Payload crosses the wire.
type Page struct {
	Component page.Component
	Props     any
	Meta      page.Meta

	ActiveKey string
	Status    int
}

func (p Page) buildPayload(c *gin.Context) page.Payload {
	payload := page.Payload{
		Component: p.Component,
		Props:     p.Props,
		Meta:      p.Meta,
		Layout:    buildLayout(c, p.ActiveKey),
		URL:       buildPageURL(c),
		Version:   page.Version,
	}
	payload.Layout.Icons = pageIcons(payload)
	return payload
}
