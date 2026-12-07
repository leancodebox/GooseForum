package sensitivewordservice

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

func TestExternalDetector(t *testing.T) {
	items := []Item{{Key: "nickname", Text: "昵称"}, {Key: "bio", Text: "原文"}}
	payload := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got []Item
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer secret" || json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, items) {
			t.Error("incorrect detector request")
		}
		_, _ = w.Write([]byte(<-payload))
	}))
	defer server.Close()
	config := pageConfig.SensitiveWordConfig{Provider: "external", URL: server.URL, Token: "secret"}
	payload <- `[{"key":"bio","decision":"sensitive","reason":"命中"},{"key":"nickname","decision":"pass"}]`
	got, err := CheckItems(t.Context(), config, items...)
	if err != nil || !got["nickname"].Passed || got["bio"].Passed || got["bio"].Content != "原文" || got["bio"].Reason != "命中" {
		t.Fatalf("results %v, error %v", got, err)
	}
	for _, invalid := range []string{`[]`, `[{"key":"bio","decision":"pass"},{"key":"bio","decision":"pass"}]`, `[{"key":"nickname","decision":"pass"},{"key":"other","decision":"pass"}]`, `[{"key":"nickname","decision":"pass"},{"key":"bio"}]`, `{}`, `null`} {
		payload <- invalid
		if _, err := CheckItems(t.Context(), config, items...); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
}
