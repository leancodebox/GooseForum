package api

import (
	"crypto/rand"
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	nm "github.com/leancodebox/GooseForum/app/models/forum/notificationmail"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Subscription struct {
	Enabled  bool     `json:"enabled"`
	Revision uint64   `json:"revision"`
	Types    []string `json:"types"`
}

func InteractionVisit(req component.BetterRequest[component.Null]) component.Response {
	if hotdataserve.GetMailSettingsConfigCache().InteractionsEnabled() {
		if err := nm.Visit(req.UserId, time.Now()); err != nil {
			return component.FailResponseCode(component.MessageOperationFailed, nil)
		}
	}
	return component.SuccessResponse(nil)
}

func InteractionPreferences(req component.BetterRequest[component.Null]) component.Response {
	return preferencesFor(req.UserId)
}
func preferencesFor(id uint64) component.Response {
	s, err := nm.Get(id)
	u, e := users.Get(id)
	if err != nil || e != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	cfg := hotdataserve.GetMailSettingsConfigCache()
	p := cfg.Interaction
	if p == nil {
		p = pageConfig.DefaultInteraction()
	}
	_, domain, ok := strings.Cut(u.Email, "@")
	address := ""
	if ok {
		address = "***@" + domain
	}
	return component.SuccessResponse(gin.H{"enabled": s.Enabled && s.Address == u.Email, "types": s.Types, "revision": s.Revision, "available": cfg.InteractionsEnabled() && ok && u.IsActivated == users.ActivationSuccess, "address": address, "allowed": p.AllowedTypes, "daily": p.DailyUserLimit, "hours": p.MinIntervalHours})
}

func SaveInteractionPreferences(req component.BetterRequest[Subscription]) component.Response {
	id := req.UserId
	s, err := nm.Get(id)
	v := req.Params
	if err != nil || s.Revision != v.Revision {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	invalid := component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	if !v.Enabled || len(v.Types) == 0 {
		s.Enabled = false
		s.Token = ""
	} else {
		cfg := hotdataserve.GetMailSettingsConfigCache()
		u, e := users.Get(id)
		if e != nil || u.Email == "" || u.IsActivated != users.ActivationSuccess || !pageConfig.ValidMailTypes(v.Types) {
			return invalid
		}
		starting := !s.Enabled || s.Address != u.Email
		for _, t := range v.Types {
			if (!cfg.InteractionsEnabled() || !slices.Contains(cfg.Interaction.AllowedTypes, t)) && (starting || !slices.Contains(s.Types, t)) {
				return invalid
			}
		}
		now := time.Now()
		if starting {
			s.Token = rand.Text()
		}
		s.Address = u.Email
		s.Enabled = true
		s.Types = v.Types
		s.Visit = now.UnixMilli()
	}
	if nm.Save(s) != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return preferencesFor(id)
}

// Mail scanners can open the link without changing the subscription.
func MailAction(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	token := c.Param("token")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'")
	if err != nil || id == 0 || len(token) < 20 {
		c.AbortWithStatus(404)
		return
	}
	label := "取消订阅 / Unsubscribe"
	if c.Request.Method == http.MethodGet {
		c.Data(200, "text/html; charset=utf-8", []byte(`<meta name="viewport" content="width=device-width"><h2>GooseForum</h2><form method="post"><button>`+label+`</button></form>`))
		return
	}

	err = nm.Disable(id, token)
	if err == nm.ErrConflict {
		c.String(http.StatusGone, "链接已失效 / Link expired")
		return
	}
	if err != nil {
		c.AbortWithStatus(409)
		return
	}
	c.String(200, "已处理 / Done")
}
