package emailactivationservice

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

const (
	resendDailyLimit  = 3
	resendInterval    = time.Minute
	ResendStatePrefix = "activation-email:resend:"
)

var (
	ErrDisabled        = errors.New("email activation resend disabled")
	ErrAlreadyVerified = errors.New("email activation already verified")
	ErrCooldown        = errors.New("email activation resend cooldown")
	ErrDailyLimit      = errors.New("email activation resend daily limit")
)

type ResendResult struct {
	RemainingToday    int
	RetryAfterSeconds int64
	DailyLimit        int
}

type resendState struct {
	Count      int   `json:"count"`
	LastSentAt int64 `json:"lastSentAt"`
}

func Resend(userEntity users.EntityComplete) (ResendResult, error) {
	result := ResendResult{DailyLimit: resendDailyLimit}
	if !userEntity.NeedsEmailVerification(hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification) {
		if userEntity.IsActivated != users.ActivationPending {
			return result, ErrAlreadyVerified
		}
		return result, ErrDisabled
	}

	if userEntity.IsActivated != users.ActivationPending {
		return result, ErrAlreadyVerified
	}

	result, err := consumeQuota(userEntity.Id, time.Now())
	if err != nil {
		return result, err
	}

	if err = SendActivationEmail(&userEntity); err != nil {
		slog.Info("验证邮件重发失败", "userId", userEntity.Id, "error", err)
		return result, err
	}

	return result, nil
}

func consumeQuota(userID uint64, now time.Time) (ResendResult, error) {
	result := ResendResult{DailyLimit: resendDailyLimit}
	key, ttl := resendKey(userID, now)
	err := sharedcache.UpdateState(key, ttl, func(current []byte, exists bool) (sharedcache.StateAction, []byte, error) {
		state := resendState{}
		if exists && len(current) > 0 {
			if err := json.Unmarshal(current, &state); err != nil {
				state = resendState{}
			}
		}

		if state.LastSentAt > 0 {
			nextAllowedAt := time.Unix(state.LastSentAt, 0).Add(resendInterval)
			if now.Before(nextAllowedAt) {
				result.RetryAfterSeconds = max(int64(nextAllowedAt.Sub(now).Seconds()), 1)
				return sharedcache.StateKeep, nil, ErrCooldown
			}
		}
		if state.Count >= resendDailyLimit {
			return sharedcache.StateKeep, nil, ErrDailyLimit
		}

		state.Count++
		state.LastSentAt = now.Unix()
		data, err := json.Marshal(state)
		if err == nil {
			result.RemainingToday = max(resendDailyLimit-state.Count, 0)
		}
		return sharedcache.StateSet, data, err
	})
	return result, err
}

func resendKey(userID uint64, now time.Time) (string, time.Duration) {
	day := now.Format("20060102")
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	ttl := max(time.Until(tomorrow)+time.Hour, time.Hour)
	return ResendStatePrefix + strconv.FormatUint(userID, 10) + ":" + day, ttl
}

// MergeResendState combines quota consumed by independent Badger writers.
func MergeResendState(previous, incoming []byte) ([]byte, error) {
	var left, right resendState
	if previous != nil {
		if err := json.Unmarshal(previous, &left); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(incoming, &right); err != nil {
		return nil, err
	}
	for _, state := range []resendState{left, right} {
		if state.Count < 0 || state.Count > resendDailyLimit || state.LastSentAt < 0 {
			return nil, errors.New("invalid activation email resend state")
		}
	}
	return json.Marshal(resendState{
		Count:      min(resendDailyLimit, left.Count+right.Count),
		LastSentAt: max(left.LastSentAt, right.LastSentAt),
	})
}
