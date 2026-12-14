package component

import (
	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"testing"
)

func TestRequestUserTrustInvalidation(t *testing.T) {
	c := &gin.Context{}
	c.Set("userId", uint64(7))
	SetAuthenticatedAccount(c, users.AccountState{Id: 7, TokenVersion: 42})
	if RequestUser(c, 7).Account.Id != 7 || RequestUser(c, 8).Account.Id != 0 {
		t.Fatal("wrong request identity")
	}
	InvalidateRequestTrust(c)
	if RequestUser(c, 7).Account.Id != 0 || AuthenticatedAccount(c, 7).TokenVersion != 42 {
		t.Fatal("review must invalidate only the trust shortcut")
	}
}
