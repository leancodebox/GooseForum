package topicsummaryservice

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/aiservice"
)

const defaultSummaryPrompt = "请为以下论坛主题生成一段简洁、准确的摘要，保留核心观点和关键信息。使用与原文相同的语言，不添加原文没有的信息，不使用 Markdown 格式，不添加「本文介绍了」等引导语，直接输出摘要内容。"

const (
	Local    = "local"
	Model    = "model"
	External = "external"
)

type Config struct {
	Revision      uint64              `json:"revision"`
	ModelRevision uint64              `json:"modelRevision,omitempty"`
	Method        string              `json:"method"`
	Model         *aiservice.ModelRef `json:"model"`
	MinLength     int                 `json:"minLength"`
	TargetLength  int                 `json:"targetLength"`
	MaxInput      int                 `json:"maxInput"`
	Prompt        string              `json:"prompt"`
	URL           string              `json:"url"`
	Token         string              `json:"token,omitempty"`
	HasToken      bool                `json:"hasToken,omitempty"`
	ClearToken    bool                `json:"clearToken,omitempty"`
	DefaultPrompt string              `json:"defaultPrompt,omitempty"`
}

var (
	invalid = errors.New("aiSummaryInvalid")
	changed = errors.New("aiChanged")
)

var read = hotdataserve.PageConfigReader(decodeConfig)

func decodeConfig(get func(string) (string, bool)) (Config, string, error) {
	c := Config{Method: Local, MinLength: 500, TargetLength: 150, MaxInput: 8000, Prompt: defaultSummaryPrompt}
	if raw, ok := get(pageConfig.TopicSummarySettings); ok {
		if json.Unmarshal([]byte(raw), &c) != nil {
			return Config{}, "", invalid
		}
		return c, raw, nil
	}
	// Read the original embedded configuration until the first independent save.
	if raw, ok := get(pageConfig.AISettings); ok {
		var old struct {
			Summary *struct {
				Config
				Enabled bool `json:"enabled"`
			} `json:"summary"`
		}
		if json.Unmarshal([]byte(raw), &old) == nil && old.Summary != nil {
			s := old.Summary
			c.MinLength, c.TargetLength, c.MaxInput, c.Prompt, c.Model = s.MinLength, s.TargetLength, s.MaxInput, s.Prompt, s.Model
			if s.Enabled {
				c.Method = Model
			}
		}
	}
	return c, "", nil
}

func Settings() (Config, error) {
	c, _, err := read()
	if c.Model != nil {
		ref := *c.Model
		c.Model = &ref
	}
	c.DefaultPrompt = defaultSummaryPrompt
	c.HasToken, c.Token = c.Token != "", ""
	return c, err
}

func ValidateModelChange(next aiservice.Config) error {
	c, _, err := read()
	if err != nil {
		return err
	}
	if c.Method == Model && c.Model != nil && !next.ModelEnabled(c.Model) {
		return errors.New("aiSummaryModelMissing")
	}
	return nil
}

func prepare(c Config) (Config, string, error) {
	old, raw, err := read()
	if err != nil {
		return Config{}, "", err
	}
	if c.Revision != old.Revision {
		return Config{}, "", changed
	}
	c.Prompt = strings.TrimSpace(c.Prompt)
	c.URL = strings.TrimSpace(c.URL)
	c.Token = strings.TrimSpace(c.Token)
	if c.ClearToken {
		c.Token = ""
	} else if c.Token == "" && old.Token != "" {
		if old.URL != c.URL {
			return Config{}, "", errors.New("aiSummaryTokenChanged")
		}
		c.Token = old.Token
	}
	c.HasToken, c.ClearToken, c.DefaultPrompt = false, false, ""
	if c.Method == External || c.URL != "" || c.Token != "" {
		u, e := url.Parse(c.URL)
		if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Fragment != "" || len(c.URL) > 2048 || len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
			return Config{}, "", errors.New("aiSummaryEndpoint")
		}
	}
	if c.MinLength < 1 || c.MaxInput < c.MinLength || c.MaxInput > 64000 || c.TargetLength < 1 || c.TargetLength > 255 || utf8.RuneCountInString(c.Prompt) > 4000 {
		return Config{}, "", invalid
	}
	switch c.Method {
	case Model:
		if c.Prompt == "" {
			return Config{}, "", invalid
		}
		ai, e := aiservice.Settings()
		if e == nil && c.ModelRevision != ai.Revision {
			return Config{}, "", changed
		}
		if e != nil || !ai.Enabled || !ai.ModelEnabled(c.Model) {
			return Config{}, "", errors.New("aiDefaultMissing")
		}
	case Local, External:
	default:
		return Config{}, "", invalid
	}
	return c, raw, nil
}

func Save(next Config) error {
	c, raw, err := prepare(next)
	if err != nil {
		return err
	}
	c.Revision++
	// The revision guards the administrator's selection, not future runs.
	c.ModelRevision = 0
	data, err := json.Marshal(c)
	if err != nil || len(data) > 65535 {
		return invalid
	}
	if err = pageConfig.SaveVersionedSettings(pageConfig.TopicSummarySettings, raw, string(data)); errors.Is(err, pageConfig.ErrAIConflict) {
		return changed
	} else if err != nil {
		return errors.New("saveFailed")
	}
	return nil
}

// A model service edit only invalidates work that uses a model.
type Version struct{ Summary, AI uint64 }

func CurrentVersion() Version {
	c, _, err := read()
	if err != nil {
		return Version{}
	}
	switch c.Method {
	case External:
		return Version{Summary: c.Revision}
	case Model:
		if revision := aiservice.ModelRevision(c.Model); revision != 0 {
			return Version{Summary: c.Revision, AI: revision}
		}
	}
	return Version{}
}
