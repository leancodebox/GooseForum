package forum

import (
	"log/slog"
	"net/http"
	"net/url"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
)

const accessSnapshotContextKey = "forumAccessSnapshot"

func requestAccessSnapshot(c fiber.Ctx) (accesscontrol.Snapshot, bool) {
	if snapshot, ok := c.Locals(accessSnapshotContextKey).(accesscontrol.Snapshot); ok {
		return snapshot, true
	}
	snapshot, err := component.RequestUser(c, component.LoginUserId(c)).Resolve()
	if err != nil {
		slog.Error("resolve request access snapshot failed", "path", c.Path(), "err", err)
		c.Status(http.StatusServiceUnavailable)
		return accesscontrol.Snapshot{}, false
	}
	c.Locals(accessSnapshotContextKey, snapshot)
	return snapshot, true
}

// cachedAccessSnapshot returns the snapshot the handler already resolved for this
// request. It never resolves nor aborts, so payload builders can stay side-effect
// free; when no handler resolved one it falls back to the empty snapshot, which
// reads as "nothing is readable" and keeps the caller fail-closed.
func cachedAccessSnapshot(c fiber.Ctx) accesscontrol.Snapshot {
	return fiber.Locals[accesscontrol.Snapshot](c, accessSnapshotContextKey)
}

func redirectGuestToLogin(c fiber.Ctx) {
	c.Redirect().Status(http.StatusFound).To("/login?redirect=" + url.QueryEscape(c.OriginalURL()))
}
