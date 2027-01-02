package api

import (
	"context"
	"github.com/leancodebox/GooseForum/app/bundles/clientbroadcast"

	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/accesscontrol"
	"github.com/leancodebox/GooseForum/app/service/moderationservice"
	"github.com/leancodebox/GooseForum/app/service/unreadservice"
	"github.com/leancodebox/GooseForum/resource"
)

type otherUnreadState struct {
	Messages          bool `json:"messages"`
	ModerationReports bool `json:"moderationReports"`
}

type siteUnreadState struct {
	otherUnreadState
	Notifications bool `json:"notifications"`
}

func GetSiteStatus(req component.BetterRequest[struct{}]) component.Response {
	req.GinContext.Header("Cache-Control", "private, no-store")
	result := publicSiteStatus(req.GinContext.Request.Context())
	if err := addUnreadSnapshot(req.GinContext.Request.Context(), result, component.RequestUser(req.GinContext, req.UserId), "", true); err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(result)
}

// Capture the position before reading state so concurrent changes remain replayable.
func addUnreadSnapshot(ctx context.Context, result component.DataMap, viewer accesscontrol.UserContext, cursor string, includeNotifications bool) error {
	userID := viewer.ID
	if userID == 0 {
		return nil
	}
	batch, err := clientbroadcast.Read(ctx, clientbroadcast.User(userID), cursor)
	if err != nil {
		return err
	}
	unread, err := siteUnreadStatus(ctx, viewer, result)
	if err != nil {
		return err
	}
	result["unreadCursor"] = batch.Cursor
	if len(batch.Changes) > 0 {
		result["unreadChanges"] = batch.Changes
	}
	if batch.Reset {
		result["unreadReset"] = true
	}
	result["unread"] = unread.otherUnreadState
	if includeNotifications {
		result["unread"] = unread
	}
	return nil
}

func publicSiteStatus(ctx context.Context) component.DataMap {
	result := component.DataMap{"deploymentId": resource.DeploymentID()}
	position, err := clientbroadcast.Read(ctx, clientbroadcast.Site(), "")
	if id, err := hotdataserve.PublicTopicMaxID(ctx); err == nil {
		result["publicMaxTopicId"] = id
	}
	if _, ok := result["publicMaxTopicId"]; ok && err == nil {
		result["siteCursor"] = position.Cursor
	}
	return result
}

func siteUnreadStatus(ctx context.Context, viewer accesscontrol.UserContext, result component.DataMap) (*siteUnreadState, error) {
	userID := viewer.ID
	snapshot, err := viewer.ResolveForSiteStatus(ctx)
	if err != nil {
		return nil, err
	}
	status, err := unreadservice.ReadStatus(ctx, userID, snapshot.ReadableCategoryIDs(), !snapshot.HasGlobalManage())
	if err != nil {
		return nil, err
	}
	head, open, err := moderationservice.ReportState(ctx, snapshot.HasGlobalManage(), snapshot.ManageableCategoryIDs(), "")
	if err != nil {
		return nil, err
	}
	result["reportCursor"] = head
	return &siteUnreadState{
		Notifications: status.Notifications,
		otherUnreadState: otherUnreadState{
			Messages:          status.Messages,
			ModerationReports: open,
		},
	}, nil
}
