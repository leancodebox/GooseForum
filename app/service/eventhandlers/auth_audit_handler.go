package eventhandlers

import (
	"context"
	"log/slog"

	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/service/iplocationservice"
	"github.com/leancodebox/GooseForum/app/service/loginlogservice"
)

func handleAuthAuditLog(ctx context.Context, events *loginlogservice.AuthAuditLogRequested) error {
	continent, country, province, city, district, isp := "", "", "", "", "", ""
	if events.ClientIP != "" {
		continent, country, province, city, district, isp = iplocationservice.LookupRegion(events.ClientIP)
	}

	row := authsessions.Log{
		UserId:          events.UserID,
		UserAuthTokenId: events.UserAuthTokenID,
		Action:          loginlogservice.Clip(events.Action, 32),
		AuthMethod:      loginlogservice.Clip(events.AuthMethod, 32),
		OAuthProvider:   loginlogservice.Clip(events.OAuthProvider, 64),
		Result:          loginlogservice.Clip(events.Result, 16),
		Reason:          loginlogservice.Clip(events.Reason, 256),
		ClientIP:        loginlogservice.Clip(events.ClientIP, 45),
		UserAgent:       loginlogservice.Clip(events.UserAgent, 512),
		Continent:       loginlogservice.Clip(continent, 64),
		Country:         loginlogservice.Clip(country, 64),
		Province:        loginlogservice.Clip(province, 64),
		City:            loginlogservice.Clip(city, 64),
		District:        loginlogservice.Clip(district, 64),
		ISP:             loginlogservice.Clip(isp, 64),
		CreatedAt:       events.CreatedAt,
	}
	if err := authsessions.CreateSecurityLog(&row); err != nil {
		slog.Error("Authentication audit write failed", "action", row.Action, "error", err)
		return err
	}
	return nil
}
