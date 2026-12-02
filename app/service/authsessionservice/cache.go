package authsessionservice

import (
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
)

var cachedSessions = newSessionCache()

// ConfigureCache selects the dedicated session cache before requests are served.
func ConfigureCache() {
	cachedSessions = newSessionCache()
}

func newSessionCache() sharedcache.SessionCache[authsessions.Token] {
	return sharedcache.NewSessionCache(
		func(token authsessions.Token) sharedcache.SessionMetadata {
			return sharedcache.SessionMetadata{
				ID:         token.Id,
				UserID:     token.UserId,
				ExpiresAt:  token.ExpiresAt,
				LastSeenAt: token.LastSeenAt,
			}
		},
		func(token authsessions.Token, expiresAt, lastSeenAt time.Time) authsessions.Token {
			token.ExpiresAt = expiresAt
			token.LastSeenAt = lastSeenAt
			return token
		},
	)
}
