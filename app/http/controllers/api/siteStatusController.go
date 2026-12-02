package api

import (
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/unreadservice"
	"github.com/leancodebox/GooseForum/resource"
)

// GetSiteStatus keeps public deployment detection independent of user queries.
func GetSiteStatus(req component.BetterRequest[struct{}]) component.Response {
	req.GinContext.Header("Cache-Control", "private, no-store")
	result := component.DataMap{"deploymentId": resource.DeploymentID()}
	if id, err := hotdataserve.PublicTopicMaxID(); err == nil {
		result["publicMaxTopicId"] = id
	}
	if req.UserId != 0 {
		if unread := siteUnreadStatus(req.UserId); unread != nil {
			result["unread"] = unread
		}
	}
	return component.SuccessResponse(result)
}

func siteUnreadStatus(userID uint64) component.DataMap {
	snapshot, err := accesscontrol.Resolve(userID)
	if err != nil {
		return nil
	}
	status := unreadservice.GetStatusForAudience(userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
	return component.DataMap{
		"notifications":          status.Notifications,
		"messages":               status.Messages,
		"moderationReports":      moderationservice.HasOpenReportsForScope(snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs()),
		"latestNotificationType": status.LatestNotificationType,
	}
}
