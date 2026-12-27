package authsessions

import (
	"context"
	"encoding/json"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/iplocation"
)

func CreateToken(token *Token) error {
	return builder().Create(token).Error
}

func RevokeAllTokens(userID uint64, now time.Time) error {
	return builder().Where("user_id = ? AND revoked_at IS NULL", userID).Update("revoked_at", now).Error
}

func CreateSecurityLog(log *Log) error {
	return logBuilder().Create(log).Error
}

func SetLogLocation(ctx context.Context, id uint64, ip string, location *iplocation.Location) error {
	data, err := json.Marshal(location)
	if err != nil {
		return err
	}
	return logBuilder().WithContext(ctx).Where("id = ? AND client_ip = ? AND ip_location IS NULL", id, ip).UpdateColumn("ip_location", string(data)).Error
}
