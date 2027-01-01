package api

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/unreadservice"
)

type SiteEventsQuery struct {
	ReportCursor  string  `query:"reportCursor" binding:"max=32"`
	SiteCursor    string  `query:"siteCursor" binding:"max=64"`
	Cursor        string  `query:"unreadCursor" binding:"max=64"`
	ViewerID      *uint64 `query:"viewerId"`
	Notifications *bool   `query:"notifications"`
	PublicMax     *uint64 `query:"publicMaxTopicId"`
	Reports       *bool   `query:"moderationReports"`
}

type clientMessage[T any] struct {
	Channel string `json:"channel"`
	Type    string `json:"type"`
	Data    T      `json:"data"`
}

type notificationDot struct {
	Notifications bool `json:"notifications"`
}

const maxEventCategoryScopes = 64

func appendEventCategoryScopes(scopes []clientbroadcast.Scope, categories iter.Seq[uint64]) []clientbroadcast.Scope {
	// Wake broadly for large moderator scopes. The response is always computed
	// from current permissions and contains no data from the wake-up signal.
	start := len(scopes)
	for id := range categories {
		if len(scopes)-start == maxEventCategoryScopes {
			return append(scopes[:start], clientbroadcast.AllCategories())
		}
		scopes = append(scopes, clientbroadcast.Category(id))
	}
	return scopes
}

type SiteEventsController struct {
	Stopping <-chan struct{}
}

var errEventsStopping = errors.New("site event stream stopping")

// Keep the non-event status fields on the same poll during the transition.
func (stream SiteEventsController) GetSiteEvents(c fiber.Ctx) {
	c.Set("Cache-Control", "private, no-store")
	var q SiteEventsQuery
	if err := c.Bind().Query(&q); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	ctx := c.Context()
	userID := fiber.Locals[uint64](c, "userId")
	viewer := component.RequestUser(c, userID)
	// A tab may still belong to a previous viewer after another tab changes the login cookie.
	if q.ViewerID != nil {
		if *q.ViewerID != userID {
			c.Status(http.StatusConflict)
			return
		}
		c.Set("X-Goose-Event-Viewer", strconv.FormatUint(userID, 10))
	}
	if q.SiteCursor != "" || q.PublicMax != nil || (userID != 0 && (q.Notifications != nil || q.Reports != nil || q.ReportCursor != "")) {
		refresh := func() (accesscontrol.UserContext, error) {
			user := accesscontrol.UserContext{ID: userID}
			if userID == 0 {
				return user, nil
			}
			account, err := authsessionservice.Recheck(c, userID)
			user.Account = account
			return user, err
		}
		event, err := stream.waitForSiteEvent(ctx, viewer, q, refresh)
		if err == nil && event == nil {
			viewer, err = refresh()
		}
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, authsessionservice.ErrInvalidSession) {
			c.Status(http.StatusConflict)
			return
		}
		if errors.Is(err, errEventsStopping) || errors.Is(err, authsessionservice.ErrUnavailable) {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		if event != nil {
			c.Status(http.StatusOK).JSON(event)
			return
		}
	}

	result := publicSiteStatus(ctx)
	if q.SiteCursor != "" && result["siteCursor"] == nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	if err := addUnreadSnapshot(ctx, result, viewer, q.Cursor, q.Notifications == nil || q.Cursor != ""); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusOK).JSON([]clientMessage[component.DataMap]{{Channel: "site", Type: "status.snapshot", Data: result}})
}

func notificationMessage(value bool) clientMessage[notificationDot] {
	return clientMessage[notificationDot]{Channel: "me", Type: "notifications.changed", Data: notificationDot{Notifications: value}}
}

// Timeout falls through to the normal snapshot to reconcile missed broadcasts.
func (stream SiteEventsController) waitForSiteEvent(ctx context.Context, viewer accesscontrol.UserContext, q SiteEventsQuery, refresh func() (accesscontrol.UserContext, error)) ([]any, error) {
	userID := viewer.ID
	select {
	case <-stream.Stopping:
		return nil, errEventsStopping
	default:
	}
	// Cursor and legacy fields can coexist during rolling upgrades.
	if q.SiteCursor != "" {
		q.PublicMax = nil
	}
	if q.Cursor != "" {
		q.Notifications = nil
	}
	if q.ReportCursor != "" {
		q.Reports = nil
	}
	resolve := func(user accesscontrol.UserContext) (accesscontrol.Snapshot, error) {
		if userID == 0 || (q.Cursor == "" && q.ReportCursor == "" && q.Notifications == nil && q.Reports == nil) {
			return accesscontrol.Snapshot{}, nil
		}
		return user.ResolveForSiteStatus(ctx)
	}
	snapshot, err := resolve(viewer)
	if err != nil {
		return nil, err
	}
	// Subscribe before reading state so a change during the read can wake this poll.
	wake, unsubscribe := clientbroadcast.Subscribe(scopedEventSubscriptions(snapshot, userID, q)...)
	defer unsubscribe()
	deadline := time.NewTimer(25 * time.Second)
	defer deadline.Stop()
	publicOnly := false
	for {
		var siteChanged <-chan struct{}
		if q.SiteCursor != "" || q.PublicMax != nil {
			siteChanged = clientbroadcast.SiteChanged()
		}
		// Coalesce public invalidations into the latest visible maximum.
		// Personal changes still replay individually in the same response.
		var events []any
		if q.SiteCursor != "" {
			batch, err := clientbroadcast.Read(ctx, clientbroadcast.Site(), q.SiteCursor)
			if err != nil || batch.Reset {
				return nil, err
			}
			if len(batch.Changes) != 0 {
				id, err := hotdataserve.PublicTopicMaxID()
				if err != nil {
					return nil, err
				}
				events = append(events, publicTopicEvent(id, batch.Cursor))
			}
		} else if q.PublicMax != nil {
			id, err := hotdataserve.PublicTopicMaxID()
			if err != nil {
				return nil, err
			}
			if id != *q.PublicMax {
				return []any{publicTopicEvent(id, "")}, nil
			}
		}
		// A site signal carries no viewer-specific data. Leave personal
		// cursors untouched; concurrent changes replay on the next poll.
		if !publicOnly && userID != 0 && q.Cursor != "" {
			batch, err := clientbroadcast.Read(ctx, clientbroadcast.User(userID), q.Cursor)
			if err != nil {
				return nil, err
			}
			if batch.Reset {
				return nil, nil
			}
			if len(batch.Changes) > 0 {
				delta, err := unreadDelta(ctx, userID, batch, snapshot)
				if err != nil {
					return nil, err
				}
				events = append(events, delta)
			}
		}
		if !publicOnly {
			event, err := currentSiteEvent(ctx, userID, q, snapshot)
			if err != nil {
				return nil, err
			}
			if event != nil {
				events = append(events, event)
			}
		}
		if len(events) > 0 {
			return events, nil
		}
		select {
		case <-stream.Stopping:
			return nil, errEventsStopping
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			if q.PublicMax == nil && q.Notifications == nil && q.Reports == nil {
				return []any{}, nil
			}
			if q.Notifications == nil {
				return nil, nil
			}
			current, err := refresh()
			if err != nil {
				return nil, err
			}
			event, err := reconcileSiteEventTimeout(ctx, current, q)
			if event == nil || err != nil {
				return nil, err
			}
			return []any{event}, nil
		case <-wake:
			publicOnly = false
		case <-siteChanged:
			publicOnly = true
			continue
		}
		// Never reuse a permission snapshot across a wait.
		current, err := refresh()
		if err != nil {
			return nil, err
		}
		snapshot, err = resolve(current)
		if err != nil {
			return nil, err
		}
	}
}

func unreadDelta(ctx context.Context, userID uint64, batch clientbroadcast.Batch, snapshot accesscontrol.Snapshot) (any, error) {
	unread := component.DataMap{}
	for _, change := range batch.Changes {
		key := change.Kind.String()
		if _, ok := unread[key]; ok {
			continue
		}
		switch change.Kind {
		case clientbroadcast.Notifications:
			dot, err := unreadservice.NotificationDot(ctx, userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
			if err != nil {
				return nil, err
			}
			unread[key] = dot
		case clientbroadcast.Messages:
			dot, err := unreadservice.MessageDot(ctx, userID)
			if err != nil {
				return nil, err
			}
			unread[key] = dot
		}
	}
	return clientMessage[component.DataMap]{"me", "unread.changed", component.DataMap{"unread": unread, "unreadCursor": batch.Cursor, "unreadChanges": batch.Changes}}, nil
}

func scopedEventSubscriptions(snapshot accesscontrol.Snapshot, userID uint64, q SiteEventsQuery) []clientbroadcast.Scope {
	var scopes []clientbroadcast.Scope
	if userID != 0 {
		if q.Notifications != nil || q.Cursor != "" {
			scopes = append(scopes, clientbroadcast.User(userID))
		}
		if q.Reports != nil || q.ReportCursor != "" {
			if snapshot.HasGlobalManage() {
				scopes = append(scopes, clientbroadcast.AllCategories())
			} else {
				scopes = appendEventCategoryScopes(scopes, snapshot.ManageableCategories())
			}
		}
	}
	return scopes
}

func publicTopicEvent(id uint64, cursor string) clientMessage[component.DataMap] {
	data := component.DataMap{"publicMaxTopicId": id}
	if cursor != "" {
		data["siteCursor"] = cursor
	}
	return clientMessage[component.DataMap]{"site", "topics.publicMaxChanged", data}
}

func currentSiteEvent(ctx context.Context, userID uint64, q SiteEventsQuery, snapshot accesscontrol.Snapshot) (any, error) {
	if userID != 0 {
		if q.Notifications != nil {
			dot, err := unreadservice.NotificationDot(ctx, userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
			if err != nil {
				return nil, err
			}
			if dot != *q.Notifications {
				return notificationMessage(dot), nil
			}
		}
		if q.ReportCursor != "" {
			head, open, err := moderationservice.ReportState(ctx, snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs(), q.ReportCursor)
			if err != nil {
				return nil, err
			}
			if head != q.ReportCursor {
				return clientMessage[component.DataMap]{"me", "moderation.changed", component.DataMap{"moderationReports": open, "reportCursor": head}}, nil
			}
		} else if q.Reports != nil {
			open := moderationservice.HasOpenReportsForScope(snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs())
			if open != *q.Reports {
				return clientMessage[component.DataMap]{"me", "moderation.changed", component.DataMap{"moderationReports": open}}, nil
			}
		}
	}
	return nil, nil
}

func reconcileSiteEventTimeout(ctx context.Context, viewer accesscontrol.UserContext, q SiteEventsQuery) (any, error) {
	userID := viewer.ID
	if userID != 0 && q.Notifications != nil {
		current, err := viewer.ResolveForSiteStatus(ctx)
		if err != nil {
			return nil, err
		}
		changed, err := unreadservice.ReconcileNotificationDot(userID, current.ReadableCategoryIDs(), !current.HasGlobalManage(), *q.Notifications)
		if err != nil {
			return nil, err
		}
		if changed {
			return notificationMessage(!*q.Notifications), nil
		}
	}
	return nil, nil
}
