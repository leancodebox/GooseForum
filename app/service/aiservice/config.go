package aiservice

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
)

const (
	ChatCompletions = "chat"
	Responses       = "responses"
	Anthropic       = "anthropic"
	Gemini          = "gemini"
	// Reserved local ID, outside the provider model ID grammar.
	providerDefaultID = "@provider-default"
)

type Config struct {
	Revision  uint64     `json:"revision"`
	Enabled   bool       `json:"enabled"`
	Default   *ModelRef  `json:"defaultModel"`
	Providers []Provider `json:"providers"`
}
type ModelRef struct {
	ProviderID string `json:"providerId"`
	ModelID    string `json:"modelId"`
}
type Provider struct {
	revision    uint64
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Enabled     bool    `json:"enabled"`
	Protocol    string  `json:"protocol"`
	BaseURL     string  `json:"baseUrl"`
	APIKey      string  `json:"apiKey,omitempty"`
	HasKey      bool    `json:"hasKey,omitempty"`
	ClearKey    bool    `json:"clearKey,omitempty"`
	Proxy       Proxy   `json:"proxy"`
	Models      []Model `json:"models"`
	Timeout     int     `json:"timeout"`
	Concurrency int     `json:"concurrency"`
	RPM         int     `json:"rpm"`
	Retries     int     `json:"retries"`
}
type Proxy struct {
	Mode          string `json:"mode"`
	URL           string `json:"url,omitempty"`
	Username      string `json:"username,omitempty"`
	Password      string `json:"password,omitempty"`
	HasPassword   bool   `json:"hasPassword,omitempty"`
	ClearPassword bool   `json:"clearPassword,omitempty"`
}
type Model struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	MaxTokens int    `json:"maxTokens"`
}

var (
	invalid      = errors.New("aiInvalid")
	changed      = errors.New("aiChanged")
	credentials  = errors.New("aiReenter")
	idPattern    = regexp.MustCompile("^[a-zA-Z0-9_-]{1,80}$")
	modelPattern = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.:/@+-]{0,199}$")
)

var read = hotdataserve.PageConfigReader(decodeConfig)

func decodeConfig(get func(string) (string, bool)) (Config, string, error) {
	raw, found := get(pageConfig.AISettings)
	cfg := Config{Providers: []Provider{}}
	if found && json.Unmarshal([]byte(raw), &cfg) != nil {
		return Config{}, "", invalid
	}
	for i := range cfg.Providers {
		cfg.Providers[i].revision = cfg.Revision
	}
	return cfg, raw, nil
}

func Settings() (Config, error) {
	c, _, err := read()
	if c.Default != nil {
		ref := *c.Default
		c.Default = &ref
	}
	c.Providers = slices.Clone(c.Providers)
	for i := range c.Providers {
		p := &c.Providers[i]
		p.revision = 0
		p.Models = slices.Clone(p.Models)
		p.HasKey = p.APIKey != ""
		p.APIKey = ""
		p.Proxy.HasPassword = p.Proxy.Password != ""
		p.Proxy.Password = ""
	}
	return c, err
}

func ModelRevision(ref *ModelRef) uint64 {
	c, _, err := read()
	if err != nil || !c.Enabled || !c.ModelEnabled(ref) {
		return 0
	}
	return c.Revision
}

func validURL(raw string, proxy bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || len(raw) > 2048 || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(raw, "#\\") {
		return false
	}
	if proxy && u.Path != "" {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" || proxy && u.Scheme == "socks5"
}

func (c Config) provider(id string) Provider {
	for _, p := range c.Providers {
		if p.ID == id {
			return p
		}
	}
	return Provider{}
}

// The same merge is used for saves and probes, including unsaved edits.
func (c Config) prepare(p Provider) (Provider, error) {
	old := c.provider(p.ID)
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	p.Name = strings.TrimSpace(p.Name)
	if !idPattern.MatchString(p.ID) || p.Name == "" || len(p.Name) > 120 || !validURL(p.BaseURL, false) || p.Timeout < 1 || p.Timeout > 300 || p.Retries < 0 || p.Retries > 3 || p.Concurrency < 1 || p.Concurrency > 32 || p.RPM < 1 || p.RPM > 600 || len(p.Models) > 128 {
		return p, invalid
	}
	switch p.Protocol {
	case ChatCompletions, Responses, Anthropic, Gemini:
	default:
		return p, invalid
	}
	proxy := &p.Proxy
	switch proxy.Mode {
	case "direct":
		*proxy = Proxy{Mode: "direct"}
	case "custom":
		proxy.URL = strings.TrimRight(strings.TrimSpace(proxy.URL), "/")
		if !validURL(proxy.URL, true) || len(proxy.Username) > 255 || len(proxy.Password) > 255 {
			return p, invalid
		}
		if proxy.ClearPassword {
			proxy.Password = ""
		} else if proxy.Password == "" && old.Proxy.Password != "" {
			if proxy.URL != old.Proxy.URL || proxy.Username != old.Proxy.Username {
				return p, credentials
			}
			proxy.Password = old.Proxy.Password
		}
		if proxy.Password != "" && proxy.Username == "" {
			return p, invalid
		}
	default:
		return p, invalid
	}
	p.APIKey = strings.TrimSpace(p.APIKey)
	if p.ClearKey {
		p.APIKey = ""
	} else if p.APIKey == "" && old.APIKey != "" {
		if p.BaseURL != old.BaseURL || p.Protocol != old.Protocol || proxy.URL != old.Proxy.URL || proxy.Username != old.Proxy.Username {
			return p, credentials
		}
		p.APIKey = old.APIKey
	}
	p.ClearKey, p.HasKey, proxy.ClearPassword, proxy.HasPassword = false, false, false, false
	p.revision = 0
	if p.BaseURL == old.BaseURL && p.Protocol == old.Protocol && p.Proxy == old.Proxy && p.APIKey == old.APIKey {
		p.revision = old.revision
	}
	if strings.ContainsAny(p.APIKey, "\r\n") || len(p.APIKey) > 4096 {
		return p, invalid
	}
	return p, nil
}

func (p Provider) validModelID(id string) bool {
	return (id == providerDefaultID && p.Protocol != Gemini) || modelPattern.MatchString(id)
}

func (p Provider) model(id string) (Model, error) {
	if !p.validModelID(id) {
		return Model{}, invalid
	}
	for _, m := range p.Models {
		if m.ID == id && m.Enabled {
			return m, nil
		}
	}
	return Model{}, invalid
}
func (c Config) validate(next *Config) error {
	if c.Revision != next.Revision {
		return changed
	}
	if len(next.Providers) > 32 || next.Providers == nil {
		return invalid
	}
	ids := map[string]bool{}
	for i, p := range next.Providers {
		p, err := c.prepare(p)
		if err != nil {
			return err
		}
		if ids[p.ID] || p.Models == nil {
			return invalid
		}
		ids[p.ID] = true
		seen := map[string]bool{}
		for _, m := range p.Models {
			if seen[m.ID] || !p.validModelID(m.ID) || len(m.Name) > 120 || m.MaxTokens < 1 || m.MaxTokens > 131072 {
				return invalid
			}
			seen[m.ID] = true
		}
		next.Providers[i] = p
	}
	if ref := next.Default; ref != nil {
		p := next.provider(ref.ProviderID)
		if _, err := p.model(ref.ModelID); err != nil || !p.Enabled {
			return errors.New("aiDefaultMissing")
		}
	} else if next.Enabled {
		return errors.New("aiDefaultMissing")
	}
	return nil
}
func Save(next Config) error {
	c, raw, err := read()
	if err != nil {
		return err
	}
	if err = c.validate(&next); err != nil {
		return err
	}
	next.Revision++
	// Keep pre-split settings intact until the independent summary page is saved.
	payload := struct {
		Config
		Legacy json.RawMessage `json:"summary,omitempty"`
	}{Config: next}
	if _, migrated := hotdataserve.RawPageConfig(pageConfig.TopicSummarySettings); !migrated && raw != "" {
		var old struct {
			Summary json.RawMessage `json:"summary"`
		}
		if err := json.Unmarshal([]byte(raw), &old); err != nil {
			return invalid
		}
		payload.Legacy = old.Summary
	}
	data, err := json.Marshal(payload)
	// page_config.config is TEXT, limited to 65,535 bytes on MySQL.
	if err != nil || len(data) > 65535 {
		return invalid
	}
	if err = pageConfig.SaveVersionedSettings(pageConfig.AISettings, raw, string(data)); errors.Is(err, pageConfig.ErrAIConflict) {
		return changed
	} else if err != nil {
		return errors.New("saveFailed")
	}
	return nil
}
func (c Config) ModelEnabled(ref *ModelRef) bool {
	if ref == nil {
		ref = c.Default
	}
	if ref == nil {
		return false
	}
	p := c.provider(ref.ProviderID)
	_, err := p.model(ref.ModelID)
	return p.Enabled && err == nil
}
