package aiservice

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

type ChatRequest struct {
	Model        *ModelRef
	System, User string
	Revision     uint64
	NoRetry      bool
}
type Result struct {
	Text         string `json:"text"`
	Elapsed      int64  `json:"elapsed"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
}

var badResponse = errors.New("aiFormat")

// Chat resolves an explicit model or the site default. Never route a failure to another provider.
func Chat(ctx context.Context, in ChatRequest) (Result, error) {
	c, _, err := read()
	if err != nil {
		return Result{}, err
	}
	if in.Revision != 0 && c.Revision != in.Revision {
		return Result{}, changed
	}
	return c.chat(ctx, in)
}

func (c Config) chat(ctx context.Context, in ChatRequest) (Result, error) {
	if in.Model == nil {
		in.Model = c.Default
	}
	if !c.Enabled || in.Model == nil {
		return Result{}, invalid
	}
	p := c.provider(in.Model.ProviderID)
	if !p.Enabled {
		return Result{}, invalid
	}
	m, err := p.model(in.Model.ModelID)
	if err != nil {
		return Result{}, err
	}
	if in.NoRetry {
		p.Retries = 0
	}
	return p.chat(ctx, m, in.System, in.User)
}

func (p Provider) chat(ctx context.Context, m Model, system, user string) (Result, error) {
	path := "/chat/completions"
	type obj = map[string]any
	payload := obj{}
	if m.ID != providerDefaultID {
		payload["model"] = m.ID
	}
	switch p.Protocol {
	case ChatCompletions, Anthropic:
		messages := []obj{}
		if p.Protocol == Anthropic {
			path = "/messages"
			if system != "" {
				payload["system"] = system
			}
		} else if system != "" {
			messages = append(messages, obj{"role": "system", "content": system})
		}
		payload["messages"] = append(messages, obj{"role": "user", "content": user})
		if p.Protocol == ChatCompletions && (strings.HasPrefix(m.ID, "o1") || strings.HasPrefix(m.ID, "o3") || strings.HasPrefix(m.ID, "o4") || strings.HasPrefix(m.ID, "gpt-5")) {
			payload["max_completion_tokens"] = m.MaxTokens
		} else {
			payload["max_tokens"] = m.MaxTokens
		}
	case Responses:
		path = "/responses"
		payload["input"] = user
		payload["store"] = false
		payload["max_output_tokens"] = m.MaxTokens
		if system != "" {
			payload["instructions"] = system
		}
	case Gemini:
		if strings.ContainsAny(m.ID, "/:") {
			return Result{}, invalid
		}
		path = "/models/" + m.ID + ":generateContent"
		payload = obj{"contents": []obj{{"role": "user", "parts": []obj{{"text": user}}}}, "generationConfig": obj{"maxOutputTokens": m.MaxTokens}}
		if system != "" {
			payload["systemInstruction"] = obj{"parts": []obj{{"text": system}}}
		}
	default:
		return Result{}, invalid
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Result{}, invalid
	}
	start := time.Now()
	raw, err := p.request(ctx, path, body)
	if err != nil {
		return Result{}, err
	}
	result, err := decode(p.Protocol, raw)
	result.Elapsed = time.Since(start).Milliseconds()
	return result, err
}

type block struct {
	Type    string
	Text    string
	Thought bool
}
type content struct{ Parts []block }

func decode(protocol string, raw []byte) (Result, error) {
	var response struct {
		Choices    []struct{ Message struct{ Content string } }
		Output     []struct{ Content []block }
		Content    []block
		Candidates []struct{ Content content }
		Usage      struct {
			Input      int `json:"input_tokens"`
			Output     int `json:"output_tokens"`
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
		}
		UsageMetadata struct{ PromptTokenCount, CandidatesTokenCount int }
	}
	if json.Unmarshal(raw, &response) != nil {
		return Result{}, badResponse
	}
	u := response.Usage
	r := Result{InputTokens: u.Input, OutputTokens: u.Output}
	switch protocol {
	case ChatCompletions:
		if len(response.Choices) > 0 {
			r.Text = response.Choices[0].Message.Content
		}
		r.InputTokens, r.OutputTokens = u.Prompt, u.Completion
	case Responses:
		for _, item := range response.Output {
			for _, part := range item.Content {
				if part.Type == "output_text" {
					r.Text += part.Text
				}
			}
		}
	case Anthropic:
		for _, part := range response.Content {
			if part.Type == "text" {
				r.Text += part.Text
			}
		}
	case Gemini:
		if len(response.Candidates) > 0 {
			for _, part := range response.Candidates[0].Content.Parts {
				if !part.Thought {
					r.Text += part.Text
				}
			}
		}
		r.InputTokens, r.OutputTokens = response.UsageMetadata.PromptTokenCount, response.UsageMetadata.CandidatesTokenCount
	}
	if strings.TrimSpace(r.Text) == "" {
		return Result{}, badResponse
	}
	return r, nil
}

type Probe struct {
	Revision uint64   `json:"revision"`
	Provider Provider `json:"provider"`
	ModelID  string   `json:"modelId"`
}

func (probe Probe) Run(ctx context.Context, list bool) (any, error) {
	c, _, err := read()
	if err != nil {
		return nil, err
	}
	if probe.Revision != c.Revision {
		return nil, changed
	}
	p, err := c.prepare(probe.Provider)
	if err != nil {
		return nil, err
	}
	if list {
		path := "/models"
		if p.Protocol == Gemini {
			path += "?pageSize=1000"
		}
		data, err := p.request(ctx, path, nil)
		if err != nil {
			return nil, err
		}
		return p.modelIDs(data)
	}
	m, err := p.model(probe.ModelID)
	if err != nil || m.MaxTokens < 1 {
		return nil, invalid
	}
	m.MaxTokens = min(m.MaxTokens, 128)
	result, err := p.chat(ctx, m, "", "Reply with only OK.")
	if err != nil {
		return nil, err
	}
	for _, secret := range []string{p.APIKey, p.Proxy.Password} {
		if secret != "" {
			result.Text = strings.ReplaceAll(result.Text, secret, "***")
		}
	}
	return result, nil
}

func (p Provider) modelIDs(raw []byte) ([]string, error) {
	var response struct {
		Data   []struct{ ID string }
		Models []struct {
			Name                       string
			SupportedGenerationMethods []string
		}
	}
	if json.Unmarshal(raw, &response) != nil {
		return nil, badResponse
	}
	ids := []string{}
	for _, m := range response.Data {
		if modelPattern.MatchString(m.ID) {
			ids = append(ids, m.ID)
		}
	}
	for _, m := range response.Models {
		id := strings.TrimPrefix(m.Name, "models/")
		if modelPattern.MatchString(id) && (len(m.SupportedGenerationMethods) == 0 || slices.Contains(m.SupportedGenerationMethods, "generateContent")) {
			ids = append(ids, id)
		}
	}
	// Do not pass credentials echoed by an upstream endpoint back to the browser.
	ids = slices.DeleteFunc(ids, func(id string) bool {
		return p.APIKey != "" && strings.Contains(id, p.APIKey) || id == p.Proxy.Password
	})
	if len(ids) == 0 {
		return nil, badResponse
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
