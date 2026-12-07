package api

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/unreadservice"
)

type SiteEventsQuery struct {
	ViewerID      *uint64 `form:"viewerId"`
	Notifications *bool   `form:"notifications"`
	PublicMax     *uint64 `form:"publicMaxTopicId"`
	Reports       *bool   `form:"moderationReports"`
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
func (stream SiteEventsController) GetSiteEvents(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var q SiteEventsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	ctx := c.Request.Context()
	userID := c.GetUint64("userId")
	// A tab may still belong to a previous viewer after another tab changes the login cookie.
	if q.ViewerID != nil {
		if *q.ViewerID != userID {
			c.Status(http.StatusConflict)
			return
		}
		c.Header("X-Goose-Event-Viewer", strconv.FormatUint(userID, 10))
	}
	if q.PublicMax != nil || (userID != 0 && (q.Notifications != nil || q.Reports != nil)) {
		event, err := stream.waitForSiteEvent(ctx, userID, q)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errEventsStopping) {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		if event != nil {
			c.JSON(http.StatusOK, []any{event})
			return
		}
	}

	result := publicSiteStatus()
	if unread := siteUnreadStatus(ctx, userID); unread != nil {
		result["unread"] = unread.otherUnreadState
		if q.Notifications == nil {
			result["unread"] = unread
		}
	}
	c.JSON(http.StatusOK, []clientMessage[component.DataMap]{{Channel: "site", Type: "status.snapshot", Data: result}})
}

func notificationMessage(value bool) clientMessage[notificationDot] {
	return clientMessage[notificationDot]{Channel: "me", Type: "notifications.changed", Data: notificationDot{Notifications: value}}
}

// Timeout falls through to the normal snapshot to reconcile missed broadcasts.
func (stream SiteEventsController) waitForSiteEvent(ctx context.Context, userID uint64, q SiteEventsQuery) (any, error) {
	select {
	case <-stream.Stopping:
		return nil, errEventsStopping
	default:
	}
	scopes, err := scopedEventSubscriptions(ctx, userID, q)
	if err != nil {
		return nil, err
	}
	// Subscribe before reading state so a change during the read can wake this poll.
	wake, unsubscribe := clientbroadcast.Subscribe(scopes...)
	defer unsubscribe()
	deadline := time.NewTimer(25 * time.Second)
	defer deadline.Stop()
	for {
		var siteChanged <-chan struct{}
		if q.PublicMax != nil {
			siteChanged = clientbroadcast.SiteChanged()
		}
		event, err := currentSiteEvent(ctx, userID, q)
		if event != nil || err != nil {
			return event, err
		}
		select {
		case <-stream.Stopping:
			return nil, errEventsStopping
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return reconcileSiteEventTimeout(ctx, userID, q)
		case <-wake:
		case <-siteChanged:
		}
	}
}

func scopedEventSubscriptions(ctx context.Context, userID uint64, q SiteEventsQuery) ([]clientbroadcast.Scope, error) {
	var scopes []clientbroadcast.Scope
	if userID != 0 {
		if q.Notifications != nil {
			scopes = append(scopes, clientbroadcast.User(userID))
		}
		if q.Reports != nil {
			snapshot, err := accesscontrol.ResolveForSiteStatus(ctx, userID)
			if err != nil {
				return nil, err
			}
			if snapshot.HasGlobalManage() {
				scopes = append(scopes, clientbroadcast.AllCategories())
			} else {
				scopes = appendEventCategoryScopes(scopes, snapshot.ManageableCategories())
			}
		}
	}
	return scopes, nil
}

func currentSiteEvent(ctx context.Context, userID uint64, q SiteEventsQuery) (any, error) {
	if q.PublicMax != nil {
		id, err := hotdataserve.PublicTopicMaxID()
		if err != nil {
			return nil, err
		}
		if id != *q.PublicMax {
			return clientMessage[component.DataMap]{"site", "topics.publicMaxChanged", component.DataMap{"publicMaxTopicId": id}}, nil
		}
	}
	if userID != 0 {
		// Current permissions decide delivery even if permissions changed while waiting.
		snapshot, err := accesscontrol.ResolveForSiteStatus(ctx, userID)
		if err != nil {
			return nil, err
		}
		if q.Notifications != nil {
			dot, err := unreadservice.NotificationDot(ctx, userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
			if err != nil {
				return nil, err
			}
			if dot != *q.Notifications {
				return notificationMessage(dot), nil
			}
		}
		if q.Reports != nil {
			open := moderationservice.HasOpenReportsForScope(snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs())
			if open != *q.Reports {
				return clientMessage[component.DataMap]{"me", "moderation.changed", component.DataMap{"moderationReports": open}}, nil
			}
		}
	}
	return nil, nil
}

func reconcileSiteEventTimeout(ctx context.Context, userID uint64, q SiteEventsQuery) (any, error) {
	if userID != 0 && q.Notifications != nil {
		current, err := accesscontrol.ResolveForSiteStatus(ctx, userID)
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
