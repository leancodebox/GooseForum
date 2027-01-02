package mfaservice

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/algorithm"
	"github.com/leancodebox/GooseForum/app/bundles/preferences"
	"github.com/leancodebox/GooseForum/app/bundles/setting"
	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
	"github.com/leancodebox/GooseForum/app/models/forum/usermfa"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/loginlogservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"gorm.io/gorm"
)

var ErrVerification = errors.New("verification failed or expired")
var ErrUnavailable = errors.New("MFA encryption key is unavailable; contact the administrator")

const challengeCookie = "mfa_challenge"

type challenge struct {
	UserID, Version  uint64
	IP, UA, Redirect string
	Details          authsessionservice.LoginDetails
	Expires          time.Time
	Attempts         int
	Busy             bool
}
type pending struct {
	Secret  string
	Version uint64
	Expires time.Time
}
type budget struct{ Attempts int }

var challenges = sharedcache.NewGrouped[challenge]("mfa.challenges", 10000)
var bindings = sharedcache.New[pending]("mfa.pending", 10000)
var budgets = sharedcache.New[budget]("mfa.budgets", 10000)

func userStateKey(userID uint64) string { return fmt.Sprintf("%d:", userID) }

func clearUserState(userID uint64) error {
	if err := bindings.Delete(context.Background(), userStateKey(userID)); err != nil {
		return err
	}
	return challenges.DeleteGroup(context.Background(), userStateKey(userID))
}

func encryption() (cipher.AEAD, error) {
	value := preferences.SecretKey()
	if len(value) != 43 {
		return nil, ErrUnavailable
	}
	secret, err := base64.RawURLEncoding.Strict().DecodeString(value)
	defer clear(secret)
	if err != nil || len(secret) != 32 {
		return nil, ErrUnavailable
	}
	key, err := hkdf.Key(sha256.New, secret, nil, "gooseforum/mfa/totp/v1", 32)
	defer clear(key)
	if err != nil || len(key) != 32 {
		return nil, ErrUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrUnavailable
	}
	return cipher.NewGCM(block)
}
func seal(userID uint64, secret string) (string, error) {
	a, err := encryption()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	prefix := "v1:"
	ciphertext := a.Seal(nonce, nonce, []byte(secret), []byte(fmt.Sprintf("mfa:%s%d", prefix, userID)))
	return prefix + base64.RawStdEncoding.EncodeToString(ciphertext), nil
}
func open(userID uint64, secret string) (string, error) {
	if !strings.HasPrefix(secret, "v1:") {
		return "", ErrUnavailable
	}
	a, err := encryption()
	if err != nil {
		return "", err
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(secret, "v1:"))
	if err != nil || len(data) < a.NonceSize() {
		return "", ErrUnavailable
	}
	plain, err := a.Open(nil, data[:a.NonceSize()], data[a.NonceSize():], []byte(fmt.Sprintf("mfa:v1:%d", userID)))
	if err != nil {
		return "", ErrUnavailable
	}
	return string(plain), nil
}
func random() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	defer clear(b)
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func allow(ctx context.Context, userID uint64, ip string) bool {
	keys := []string{fmt.Sprintf("user:%d", userID), "ip:" + ip}
	for index, k := range keys {
		limit := 10
		if index == 1 {
			limit = 100
		}
		err := budgets.Update(ctx, k, func(v budget, found bool) (sharedcache.Change[budget], error) {

			if v.Attempts >= limit {
				return sharedcache.Keep[budget](), ErrVerification
			}
			v.Attempts++
			if !found {
				return sharedcache.SetTTL(v, 5*time.Minute), nil
			}
			return sharedcache.Replace(v), nil
		})
		if err != nil {
			return false
		}
	}
	return true
}
func policy(userID, version uint64) (users.MFAAuthState, error) {
	user, err := users.GetMFAAuthState(userID, version)
	if err != nil {
		return user, ErrVerification
	}
	if user.EffectiveRestriction(time.Now()) == users.RestrictionBanned {
		return user, ErrVerification
	}
	if user.NeedsEmailVerification(hotdataserve.GetSecuritySettingsConfigCache().EnableEmailVerification) {
		return user, ErrVerification
	}
	return user, nil
}
func CompleteFirstFactor(c *gin.Context, userID, version uint64, details authsessionservice.LoginDetails, redirect string) (bool, error) {
	unlock := lockOperation(userID)
	defer unlock()
	details.AuthTime = time.Now()
	if _, err := policy(userID, version); err != nil {
		return false, err
	}
	factor, err := usermfa.GetFactor(userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, authsessionservice.Issue(c, userID, version, details)
	}
	if err != nil {
		return false, err
	}
	if _, err := open(userID, factor.Secret); err != nil {
		return false, err
	}
	raw, err := random()
	if err != nil {
		return false, err
	}
	if !strings.HasPrefix(redirect, "/") || strings.HasPrefix(redirect, "//") || strings.ContainsAny(redirect, "\\\r\n") {
		redirect = "/"
	}
	raw = userStateKey(userID) + raw
	if err := challenges.Set(c.Request.Context(), raw, challenge{UserID: userID, Version: version, IP: c.ClientIP(), UA: c.Request.UserAgent(), Details: details, Redirect: redirect, Expires: time.Now().Add(5 * time.Minute)}, 5*time.Minute); err != nil {
		return false, err
	}
	authsessionservice.ClearCookie(c)
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(challengeCookie, raw, 300, "/api/mfa/login", "", !setting.IsLocal(), true)
	loginlogservice.Record(c, loginlogservice.Event{Action: "mfa_challenge", Method: details.Method, Provider: details.Provider, Result: "challenge"})
	return true, nil
}

func Login(c *gin.Context, code string) (string, error) {
	raw, _ := c.Cookie(challengeCookie)
	prefix, token, _ := strings.Cut(raw, ":")
	id, parseErr := strconv.ParseUint(prefix, 10, 64)
	if parseErr != nil || id == 0 || len(token) != base64.RawURLEncoding.EncodedLen(32) {
		loginlogservice.Failure(c, "mfa", "", "challenge_invalid")
		return "", ErrVerification
	}
	var item challenge
	err := challenges.Update(c.Request.Context(), raw, func(current challenge, found bool) (sharedcache.Change[challenge], error) {
		if !found || !current.Expires.After(time.Now()) || current.IP != c.ClientIP() || current.UA != c.Request.UserAgent() || current.Busy || current.Attempts >= 5 {
			return sharedcache.Keep[challenge](), ErrVerification
		}
		current.Attempts++
		current.Busy = true
		item = current
		return sharedcache.Replace(current), nil
	})
	if err != nil {
		loginlogservice.Failure(c, "mfa", "", "challenge_invalid")
		return "", ErrVerification
	}
	unlock := lockOperation(item.UserID)
	defer unlock()
	if !item.Expires.After(time.Now()) {
		_ = challenges.Delete(c.Request.Context(), raw)
		return "", ErrVerification
	}
	if !allow(c.Request.Context(), item.UserID, c.ClientIP()) {
		_ = challenges.Delete(c.Request.Context(), raw)
		return "", ErrVerification
	}
	err = authsessionservice.IssueVerified(c, item.UserID, item.Version, item.Details, func() error {
		if _, err := policy(item.UserID, item.Version); err != nil {
			return err
		}
		return consume(item.UserID, code)
	})
	if err != nil {
		_ = challenges.Update(c.Request.Context(), raw, func(current challenge, found bool) (sharedcache.Change[challenge], error) {
			if !found {
				return sharedcache.Keep[challenge](), nil
			}
			current.Busy = false
			return sharedcache.Replace(current), nil
		})
		loginlogservice.Record(c, loginlogservice.Event{Action: "challenge_failure", Method: "mfa", Provider: item.Details.Provider, Result: "failure", Reason: "code_rejected"})
		return "", err
	}
	_ = challenges.Delete(c.Request.Context(), raw)
	c.SetCookie(challengeCookie, "", -1, "/api/mfa/login", "", !setting.IsLocal(), true)
	return item.Redirect, nil
}
func acceptedStep(secret, code string, now time.Time) (int64, error) {
	step := now.Unix() / 30
	for _, offset := range []int64{0, -1, 1} {
		valid, err := totp.ValidateCustom(code, secret, time.Unix((step+offset)*30, 0), totp.ValidateOpts{Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if err == nil && valid {
			return step + offset, nil
		}
	}
	return 0, ErrVerification
}
func codeHash(code string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}
func consume(userID uint64, code string) error {
	factor, err := usermfa.GetFactor(userID)
	if err != nil {
		return ErrVerification
	}
	if len(code) == 6 {
		secret, err := open(userID, factor.Secret)
		if err != nil {
			return err
		}
		step, err := acceptedStep(secret, code, time.Now())
		if err != nil {
			return err
		}
		accepted, err := usermfa.AcceptStep(userID, step)
		if err != nil {
			return err
		}
		if !accepted {
			return ErrVerification
		}
		return nil
	}
	accepted, err := usermfa.ConsumeRecoveryCode(userID, codeHash(code), time.Now())
	if err != nil {
		return err
	}
	if !accepted {
		return ErrVerification
	}
	return nil
}
func Status(userID uint64) (map[string]any, error) {
	factor, err := usermfa.GetFactor(userID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	enabled := err == nil
	remaining, err := usermfa.CountUnusedRecoveryCodes(userID)
	if err != nil {
		return nil, err
	}
	_, keyErr := encryption()
	if enabled {
		_, keyErr = open(userID, factor.Secret)
	}
	return map[string]any{"enabled": enabled, "available": keyErr == nil, "remainingCodes": remaining}, nil
}
func verifyPassword(userID uint64, password string) (users.EntityComplete, error) {
	user, err := users.Get(userID)
	if err != nil {
		return user, ErrVerification
	}
	if err = algorithm.VerifyEncryptPassword(user.Password, password); err != nil {
		return user, ErrVerification
	}
	_, err = policy(userID, user.TokenVersion)
	return user, err
}

// VerifySecondFactor protects account security changes when MFA is enabled.
func VerifySecondFactor(c *gin.Context, userID uint64, code string) (err error) {
	unlock := lockOperation(userID)
	defer unlock()
	defer func() {
		if err != nil {
			loginlogservice.Record(c, loginlogservice.Event{UserID: userID, Action: "security_failure", Method: "mfa", Result: "failure", Reason: "second_factor_rejected"})
		}
	}()
	enabled, err := usermfa.HasFactor(userID)
	if err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	allowed := allow(c.Request.Context(), userID, c.ClientIP())
	if !allowed || len(code) > 128 {
		return ErrVerification
	}
	return consume(userID, strings.TrimSpace(code))
}
func Begin(c *gin.Context, userID uint64, password string) (map[string]any, error) {
	unlock := lockOperation(userID)
	defer unlock()
	allowed := allow(c.Request.Context(), userID, c.ClientIP())
	if !allowed {
		return nil, ErrVerification
	}
	user, err := verifyPassword(userID, password)
	if err != nil {
		return nil, err
	}
	status, err := Status(userID)
	if err != nil {
		return nil, err
	}
	if status["enabled"] == true {
		return nil, ErrVerification
	}
	if _, err = encryption(); err != nil {
		return nil, err
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "GooseForum", AccountName: user.Username, Period: 30, Digits: otp.DigitsSix, SecretSize: 20})
	if err != nil {
		return nil, err
	}
	secret, err := seal(userID, key.Secret())
	if err != nil {
		return nil, err
	}
	next := pending{Secret: secret, Version: user.TokenVersion, Expires: time.Now().Add(10 * time.Minute)}
	if err := bindings.Update(c.Request.Context(), userStateKey(userID), func(current pending, found bool) (sharedcache.Change[pending], error) {
		if found && current.Version > next.Version {
			return sharedcache.Keep[pending](), ErrVerification
		}
		return sharedcache.SetTTL(next, time.Until(next.Expires)), nil
	}); err != nil {
		return nil, err
	}
	return map[string]any{"secret": key.Secret(), "uri": key.URL()}, nil
}
func recoveryCodes(userID uint64) ([]string, []usermfa.RecoveryCode, error) {
	codes := make([]string, 10)
	rows := make([]usermfa.RecoveryCode, 10)
	for i := range codes {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return nil, nil, err
		}
		h := strings.ToUpper(hex.EncodeToString(b))
		codes[i] = h[:8] + "-" + h[8:16] + "-" + h[16:24] + "-" + h[24:]
		rows[i] = usermfa.RecoveryCode{UserID: userID, Hash: codeHash(codes[i])}
		clear(b)
	}
	return codes, rows, nil
}
func Change(c *gin.Context, userID uint64, password, code, action string) ([]string, error) {
	unlock := lockOperation(userID)
	defer unlock()
	if !allow(c.Request.Context(), userID, c.ClientIP()) {
		return nil, ErrVerification
	}
	user, err := verifyPassword(userID, password)
	if err != nil {
		return nil, err
	}
	var factor usermfa.Factor
	var item pending
	if action == "enable" {
		var ok bool
		item, ok, err = bindings.Get(c.Request.Context(), userStateKey(userID))
		if err != nil {
			return nil, err
		}
		exists, err := usermfa.HasFactor(userID)
		if err != nil {
			return nil, err
		}
		if exists {
			return nil, ErrVerification
		}
		if !ok || item.Version != user.TokenVersion || !item.Expires.After(time.Now()) {
			return nil, ErrVerification
		}
		secret, err := open(userID, item.Secret)
		if err != nil {
			return nil, err
		}
		step, err := acceptedStep(secret, code, time.Now())
		if err != nil {
			return nil, err
		}
		factor = usermfa.Factor{UserID: userID, Secret: item.Secret, EnabledAt: time.Now(), LastStep: step}
	} else if action == "disable" || action == "regenerate" {
		if err := consume(userID, code); err != nil {
			return nil, err
		}
	} else {
		return nil, ErrVerification
	}
	var codes []string
	var rows []usermfa.RecoveryCode
	if action != "disable" {
		codes, rows, err = recoveryCodes(userID)
		if err != nil {
			return nil, err
		}
	}
	advanced, err := users.CompareAndAdvanceTokenVersion(userID, user.TokenVersion)
	if err != nil {
		return nil, err
	}
	if !advanced {
		return nil, ErrVerification
	}
	defer userservice.InvalidateUserCaches(userID)
	// Preserve a pending binding for retry after the session version changes.
	if action == "enable" {
		if err := bindings.Update(c.Request.Context(), userStateKey(userID), func(current pending, found bool) (sharedcache.Change[pending], error) {
			if !found || current.Version != item.Version || current.Secret != item.Secret || !current.Expires.After(time.Now()) {
				return sharedcache.Keep[pending](), ErrVerification
			}
			current.Version++
			return sharedcache.Replace(current), nil
		}); err != nil {
			return nil, err
		}
	}
	if err := authsessions.RevokeAllTokens(userID, time.Now()); err != nil {
		return nil, err
	}
	if action == "disable" {
		if err := usermfa.DeleteRecoveryCodes(userID); err != nil {
			return nil, err
		}
		if _, err := usermfa.DeleteFactor(userID); err != nil {
			return nil, err
		}
	} else {
		if err := usermfa.CreateRecoveryCodes(rows); err != nil {
			return nil, err
		}
		if err := usermfa.DeleteOtherRecoveryCodes(userID, rows); err != nil {
			return nil, err
		}
		if action == "enable" {
			if err := usermfa.CreateFactor(&factor); err != nil {
				return nil, err
			}
		}
	}
	_ = clearUserState(userID)
	authsessionservice.ClearCookie(c)
	authsessionservice.LogSecurityEvent(c, userID, "mfa_"+action)
	return codes, nil
}
