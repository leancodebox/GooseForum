package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/unreadservice"
	"github.com/leancodebox/GooseForum/resource"
)

type otherUnreadState struct {
	Messages               bool   `json:"messages"`
	ModerationReports      bool   `json:"moderationReports"`
	LatestNotificationType string `json:"latestNotificationType"`
}

type siteUnreadState struct {
	otherUnreadState
	Notifications bool `json:"notifications"`
}

type SiteEventsQuery struct {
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

func GetSiteStatus(req component.BetterRequest[struct{}]) component.Response {
	req.GinContext.Header("Cache-Control", "private, no-store")
	result := publicSiteStatus()
	if unread := siteUnreadStatus(req.GinContext.Request.Context(), req.UserId); unread != nil {
		result["unread"] = unread
	}
	return component.SuccessResponse(result)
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
	var scopes []clientbroadcast.Scope
	if q.PublicMax != nil {
		scopes = append(scopes, clientbroadcast.Site())
	}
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
				for _, id := range snapshot.ManageableCategoryIDs() {
					scopes = append(scopes, clientbroadcast.Category(id))
				}
			}
		}
	}
	wake, unsubscribe := clientbroadcast.Subscribe(scopes...)
	defer unsubscribe()
	deadline := time.NewTimer(25 * time.Second)
	defer deadline.Stop()
	for {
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
		select {
		case <-stream.Stopping:
			return nil, errEventsStopping
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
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
		case <-wake:
		}
	}
}

func publicSiteStatus() component.DataMap {
	result := component.DataMap{"deploymentId": resource.DeploymentID()}
	if id, err := hotdataserve.PublicTopicMaxID(); err == nil {
		result["publicMaxTopicId"] = id
	}
	return result
}

func siteUnreadStatus(ctx context.Context, userID uint64) *siteUnreadState {
	if userID == 0 {
		return nil
	}
	snapshot, err := accesscontrol.ResolveForSiteStatus(ctx, userID)
	if err != nil {
		return nil
	}
	status := unreadservice.GetStatusForAudience(userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
	return &siteUnreadState{
		Notifications: status.Notifications,
		otherUnreadState: otherUnreadState{
			Messages:               status.Messages,
			ModerationReports:      moderationservice.HasOpenReportsForScope(snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs()),
			LatestNotificationType: status.LatestNotificationType,
		},
	}
}
