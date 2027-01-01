package component

import (
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/ftest"

	"github.com/leancodebox/GooseForum/app/models/forum/users"
)

func TestRequestUserTrustInvalidation(t *testing.T) {
	c, _ := ftest.New(nil)
	c.Locals("userId", uint64(7))
	SetAuthenticatedAccount(c, users.AccountState{Id: 7, TokenVersion: 42})
	if RequestUser(c, 7).Account.Id != 7 || RequestUser(c, 8).Account.Id != 0 {
		t.Fatal("wrong request identity")
	}
	InvalidateRequestTrust(c)
	if RequestUser(c, 7).Account.Id != 0 || AuthenticatedAccount(c, 7).TokenVersion != 42 {
		t.Fatal("review must invalidate only the trust shortcut")
	}
}
