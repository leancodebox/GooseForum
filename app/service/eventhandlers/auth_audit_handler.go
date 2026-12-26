package eventhandlers

import (
	"context"
	"log/slog"
	"strings"

	"github.com/leancodebox/GooseForum/app/service/loginlogservice"
	"github.com/leancodebox/GooseForum/app/service/iplocationservice"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
)

func Clip(value string, max int) string {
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
		Action:          Clip(events.Action, 32),
		AuthMethod:      Clip(events.AuthMethod, 32),
		OAuthProvider:   Clip(events.OAuthProvider, 64),
		Result:          Clip(events.Result, 16),
		Reason:          Clip(events.Reason, 256),
		ClientIP:        Clip(events.ClientIP, 45),
		UserAgent:       Clip(events.UserAgent, 512),
		Continent:       Clip(continent, 64),
		Country:         Clip(country, 64),
		Province:        Clip(province, 64),
		City:            Clip(city, 64),
		District:        Clip(district, 64),
		ISP:             Clip(isp, 64),
		CreatedAt:       events.CreatedAt,
	}
	if err := authsessions.CreateSecurityLog(&row); err != nil {
		slog.Error("Authentication audit write failed", "action", row.Action, "error", err)
		return err
	}
	return nil
}