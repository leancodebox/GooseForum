package api

import (
	"context"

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

func GetSiteStatus(req component.BetterRequest[struct{}]) component.Response {
	req.GinContext.Header("Cache-Control", "private, no-store")
	result := publicSiteStatus()
	if unread := siteUnreadStatus(req.GinContext.Request.Context(), req.UserId); unread != nil {
		result["unread"] = unread
	}
	return component.SuccessResponse(result)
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
