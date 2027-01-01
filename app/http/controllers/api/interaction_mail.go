package api

import (
	"crypto/rand"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	nm "github.com/leancodebox/GooseForum/app/models/forum/notificationmail"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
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
	return component.SuccessResponse(fiber.Map{"enabled": s.Enabled && s.Address == u.Email, "types": s.Types, "revision": s.Revision, "available": cfg.InteractionsEnabled() && ok && u.IsActivated == users.ActivationSuccess, "address": address, "allowed": p.AllowedTypes, "daily": p.DailyUserLimit, "hours": p.MinIntervalHours})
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
func MailAction(c fiber.Ctx) {
	id, err := strconv.ParseUint(c.Params("id"), 10, 64)
	token := c.Params("token")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("Cache-Control", "no-store")
	c.Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'")
	if err != nil || id == 0 || len(token) < 20 {
		c.Status(404)
		return
	}
	label := "取消订阅 / Unsubscribe"
	if c.Method() == http.MethodGet {
		c.Set("Content-Type", "text/html; charset=utf-8")
		c.Status(200).Send([]byte(`<meta name="viewport" content="width=device-width"><h2>GooseForum</h2><form method="post"><button>` + label + `</button></form>`))
		return
	}

	err = nm.Disable(id, token)
	if err == nm.ErrConflict {
		c.Status(http.StatusGone).SendString("链接已失效 / Link expired")
		return
	}
	if err != nil {
		c.Status(409)
		return
	}
	c.Status(200).SendString("已处理 / Done")
}
