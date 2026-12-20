package indexnow

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestOrigin(t *testing.T) {
	for _, tt := range []struct{ raw, site, status string }{
		{"  ", "", "missing"},
		{"https://example.com/", "https://example.com", "ready"},
		{"http://localhost:5234", "", "invalid"},
		{"https://example.com/forum", "", "path"},
		{"https://user@example.com", "", "invalid"},
		{"example.com", "", "invalid"},
		{"https://example.com/?foo", "", "invalid"},
	} {
		if site, status := origin(tt.raw); site != tt.site || status != tt.status {
			t.Errorf("origin(%q)=(%q, %q), want (%q, %q)", tt.raw, site, status, tt.site, tt.status)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSubmission(t *testing.T) {
	c := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.String() != "https://api.indexnow.org/indexnow" {
			t.Fatal(req.Method, req.URL)
		}
		var body struct {
			Host, Key, KeyLocation string
			URLList                []string
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Host != "example.com" || body.Key != "test1234" || body.KeyLocation != "https://example.com/indexnow-key.txt" || len(body.URLList) != 1 || body.URLList[0] != "https://example.com/post/42" {
			t.Fatalf("%+v", body)
		}
		return &http.Response{StatusCode: 202, Body: http.NoBody}, nil
	})}
	if status, err := send(c, "https://example.com", "test1234", "/post/42"); err != nil || status != 202 {
		t.Fatal(status, err)
	}
}
