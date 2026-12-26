package eventhandlers

import (
	"context"
	"log/slog"
	"strings"

	"github.com/leancodebox/GooseForum/app/service/loginlogservice"
	"github.com/leancodebox/GooseForum/app/service/iplocationservice"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
)

func clip(value string, max int) string {
	value = strings.ToValidUTF8(value, "")
	if len(value) <= max {
		return value
	}
	value = value[:max]
	return strings.ToValidUTF8(value, "")
}

func handleAuthAuditLog(ctx context.Context, events *loginlogservice.AuthAuditLogRequested) error {
	continent, country, province, city, district, isp := "", "", "", "", "", ""
	if events.ClientIP != "" {
		continent, country, province, city, district, isp = iplocationservice.LookupRegion(events.ClientIP)
	}

	row := authsessions.Log{
		UserId:          events.UserID,
		UserAuthTokenId: events.UserAuthTokenID,
		Action:          clip(events.Action, 32),
		AuthMethod:      clip(events.AuthMethod, 32),
		OAuthProvider:   clip(events.OAuthProvider, 64),
		Result:          clip(events.Result, 16),
		Reason:          clip(events.Reason, 256),
		ClientIP:        clip(events.ClientIP, 45),
		UserAgent:       clip(events.UserAgent, 512),
		Continent:       clip(continent, 64),
		Country:         clip(country, 64),
		Province:        clip(province, 64),
		City:            clip(city, 64),
		District:        clip(district, 64),
		ISP:             clip(isp, 64),
		CreatedAt:       events.CreatedAt,
	}
	if err := authsessions.CreateSecurityLog(&row); err != nil {
		slog.Error("Authentication audit write failed", "action", row.Action, "error", err)
		return err
	}
	return nil
}