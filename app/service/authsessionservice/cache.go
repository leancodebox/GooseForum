package authsessionservice

import (
	"context"
	"errors"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/sharedcache"
	"github.com/leancodebox/GooseForum/app/models/forum/authsessions"
)

const sessionCacheTTL = 15 * time.Second
const sessionCacheName = "session-snapshots"

// Each service instance opens the same namespace when Redis is configured.
var cachedSessions = sharedcache.NewFenced[authsessions.Token](sessionCacheName, 10000)

func updateCachedTimes(ctx context.Context, session authsessions.Token) error {
	return cachedSessions.Update(ctx, session.TokenHash, func(old authsessions.Token, found bool) (sharedcache.Change[authsessions.Token], error) {
		if !found || old.Id != session.Id {
			return sharedcache.Keep[authsessions.Token](), nil
		}
		if session.ExpiresAt.After(old.ExpiresAt) {
			old.ExpiresAt = session.ExpiresAt
		}
		if session.LastSeenAt.After(old.LastSeenAt) {
			old.LastSeenAt = session.LastSeenAt
		}
		return sharedcache.Replace(old), nil
	})
}

// Database revocation has committed. Finish fencing pending loads even if the
// original request was canceled, within one budget for the whole batch.
func invalidateHashes(parent context.Context, hashes ...string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
	defer cancel()
	var err error
	for _, hash := range hashes {
		if ctx.Err() != nil {
			return errors.Join(err, ctx.Err())
		}
		if e := cachedSessions.Delete(ctx, hash); e != nil {
			err = errors.Join(err, e)
		}
	}
	return err
}
