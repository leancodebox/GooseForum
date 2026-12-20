package aiservice

import (
	"encoding/json"
	"errors"
	"github.com/leancodebox/GooseForum/app/bundles/endpoint"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

func provider() Provider {
	return Provider{ID: "one", Name: "Test", BaseURL: "https://example.org/v1", Protocol: ChatCompletions, Enabled: true, APIKey: "test-key", Timeout: 10, Concurrency: 2, RPM: 60, Proxy: Proxy{Mode: "direct"}, Models: []Model{{ID: "demo", Enabled: true, MaxTokens: 256}}}
}

func TestSettings(t *testing.T) {
	db := dbconnect.Connect()
	if err := db.AutoMigrate(&pageConfig.Entity{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("page_type = ?", pageConfig.AISettings).Delete(&pageConfig.Entity{})
		_ = hotdataserve.PageConfigsChanged(t.Context())
	})
	save := func(cfg Config) {
		if err := Save(cfg); err != nil {
			t.Fatal(err)
		}
		if err := hotdataserve.PageConfigsChanged(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	p := provider()
	p.Proxy = Proxy{Mode: "custom", URL: "socks5://example.org:1080", Username: "u", Password: "test-pass"}
	cfg := Config{Providers: []Provider{p}, Enabled: true, Default: &ModelRef{"one", "demo"}}
	save(cfg)
	if !errors.Is(Save(cfg), changed) {
		t.Fatal("stale request accepted")
	}
	safe, err := Settings()
	if err != nil || len(safe.Providers) != 1 {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(safe)
	if strings.Contains(string(raw), "test-pass") || strings.Contains(string(raw), "test-key") || !safe.Providers[0].HasKey || !safe.Providers[0].Proxy.HasPassword {
		t.Fatal("credentials exposed or missing")
	}
	save(safe)
	saved, _, err := read()
	if err != nil || saved.Providers[0].APIKey != p.APIKey || saved.Providers[0].Proxy.Password != p.Proxy.Password {
		t.Fatal("secrets lost")
	}
	safe, _ = Settings()
	safe.Providers[0].BaseURL = "https://other.example"
	if !errors.Is(Save(safe), credentials) {
		t.Fatal("credential forwarding allowed")
	}
	safe.Providers[0].ClearKey = true
	safe.Providers[0].Proxy.ClearPassword = true
	save(safe)
	safe, _ = Settings()
	if safe.Providers[0].HasKey || safe.Providers[0].Proxy.HasPassword {
		t.Fatal("secrets not cleared")
	}
	safe.Providers = []Provider{}
	if Save(safe) == nil {
		t.Fatal("dangling default")
	}
}

func TestSavedProviderConnections(t *testing.T) {
	conns := make(chan string, 5)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conns <- r.RemoteAddr
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer server.Close()
	defer clients.Reset(t.Context())
	p := provider()
	p.ID = "reuse"
	p.BaseURL = server.URL
	p.revision = 1
	call := func(p Provider) string {
		t.Helper()
		if _, err := p.chat(t.Context(), p.Models[0], "", "test"); err != nil {
			t.Fatal(err)
		}
		return <-conns
	}
	first := call(p)
	if first != call(p) {
		t.Fatal("same provider did not reuse connection")
	}
	probe := p
	probe.APIKey = "temporary"
	probe, err := (Config{Providers: []Provider{p}}).prepare(probe)
	if err != nil {
		t.Fatal(err)
	}
	if call(probe) == first || call(p) != first {
		t.Fatal("probe shared or replaced saved transport")
	}
	p.revision++
	if call(p) == first {
		t.Fatal("new revision reused old transport")
	}
}

func TestProtocols(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	for _, tc := range []struct{ protocol, path, header, reply string }{
		{ChatCompletions, "/chat/completions", "Authorization", `{"choices":[{"message":{"content":"OK"}}],"usage":{"completion_tokens":2}}`},
		{Responses, "/responses", "Authorization", `{"output":[{"content":[{"type":"output_text","text":"OK"}]}],"usage":{"output_tokens":2}}`},
		{Anthropic, "/messages", "x-api-key", `{"content":[{"type":"text","text":"OK"}],"usage":{"output_tokens":2}}`},
		{Gemini, "/models/demo:generateContent", "x-goog-api-key", `{"candidates":[{"content":{"parts":[{"thought":true,"text":"skip"},{"text":"OK"}]}}],"usageMetadata":{"candidatesTokenCount":2}}`},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path || r.Method != "POST" || !strings.Contains(r.Header.Get(tc.header), "test-key") {
					t.Error("invalid request", r.URL.Path)
				}
				var payload map[string]any
				if json.NewDecoder(r.Body).Decode(&payload) != nil {
					t.Error("bad JSON")
				}
				_, _ = w.Write([]byte(tc.reply))
			}))
			defer server.Close()
			p := provider()
			p.Protocol = tc.protocol
			p.BaseURL = server.URL
			result, err := p.chat(t.Context(), p.Models[0], "system", "prompt")
			if err != nil || result.Text != "OK" || result.OutputTokens != 2 {
				t.Fatal(result, err)
			}
		})
	}
}

func TestProxyAndLimits(t *testing.T) {
	p := provider()
	p.BaseURL = "http://127.0.0.1:12345"
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") == "" || r.URL.Host != "127.0.0.1:12345" {
			t.Error("missing proxy target or authentication")
		}
		w.WriteHeader(407)
	}))
	defer proxy.Close()
	p.Proxy = Proxy{Mode: "custom", URL: proxy.URL, Username: "proxy", Password: "secret"}
	_, code, err := p.send(t.Context(), "GET", "/models", nil)
	if code != 407 || err == nil || err.Error() != "aiProxyAuth" {
		t.Fatal(code, err)
	}
	p.ID = "limit"
	p.Concurrency = 1
	release, err := p.acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := p.acquire(); err != throttled {
		t.Fatal("exceeded concurrency")
	}
}

func TestModelListFiltersCredentials(t *testing.T) {
	p := provider()
	p.Proxy.Password = "proxy-secret"
	ids, err := p.modelIDs([]byte(`{"data":[{"id":"demo"},{"id":"echo-test-key"},{"id":"proxy-secret"},{"id":"demo"}]}`))
	if err != nil || len(ids) != 1 || ids[0] != "demo" {
		t.Fatal("unexpected model list")
	}
}

func TestModelAddresses(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1", "192.168.1.10", "10.0.0.2", "fd00::1"} {
		if _, err := endpoint.Resolve(t.Context(), host, true); err != nil {
			t.Errorf("local endpoint %s: %v", host, err)
		}
	}
	for _, host := range []string{"0.0.0.0", "169.254.169.254", "fe80::1", "100.100.100.200", "224.0.0.1"} {
		if _, err := endpoint.Resolve(t.Context(), host, false); !errors.Is(err, blocked) {
			t.Errorf("unexpectedly allowed %s", host)
		}
	}
	if _, err := endpoint.Resolve(t.Context(), "203.0.113.10", true); !errors.Is(err, blocked) {
		t.Fatal("non-local HTTP model endpoint allowed")
	}
}
