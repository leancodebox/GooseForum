package forum

import (
	"net/http/httptest"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/ftest"
)

func TestLoginInitialMode(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "default", url: "/login", want: "login"},
		{name: "register", url: "/login?mode=register", want: "register"},
		{name: "forgot", url: "/login?mode=forgot", want: "forgot"},
		{name: "legacy register", url: "/login?register=true", want: "register"},
		{name: "legacy model", url: "/login?model=register", want: "register"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			context, _ := ftest.New(httptest.NewRequest("GET", test.url, nil))
			if got := loginInitialMode(context); got != test.want {
				t.Fatalf("loginInitialMode() = %q, want %q", got, test.want)
			}
		})
	}
}
