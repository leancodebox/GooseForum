package httputil

import (
	"net/http"
	"testing"
)

func TestAddVary(t *testing.T) {
	for _, tc := range []struct {
		lines []string
		want  string
	}{
		{nil, "X-Goose-Page, Accept"},
		{[]string{"Origin, Accept-Encoding", "accept, ORIGIN", "x-goose-page"}, "Origin, Accept-Encoding, accept, x-goose-page"},
		{[]string{"Origin", "*, Accept"}, "*"},
	} {
		h := http.Header{}
		for _, line := range tc.lines {
			h.Add("Vary", line)
		}
		SetPageHeaders(h)
		SetPageHeaders(h)
		if got := h.Values("Vary"); len(got) != 1 || got[0] != tc.want {
			t.Errorf("Vary %q, want %q", got, tc.want)
		}
	}
}
