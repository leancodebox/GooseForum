package summary

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

type Config struct {
	Enabled        bool
	APIKey         string
	BaseURL        string
	Model          string
	MinLength      int
	MaxInputRunes  int
	SystemPrompt   string
	TimeoutSeconds int
}

const defaultSystemPrompt = "你是一个论坛编辑。请把用户给出的文章内容总结成一段不超过 150 字的中文摘要。只返回摘要文本，不要加任何前缀、解释或 Markdown 标记。"

func LoadConfig() Config {
	return Config{
		Enabled:        preferences.GetBool("summary.enabled", false),
		APIKey:         preferences.GetString("summary.apiKey", ""),
		BaseURL:        preferences.GetString("summary.baseURL", ""),
		Model:          preferences.GetString("summary.model", ""),
		MinLength:      preferences.GetInt("summary.minLength", 200),
		MaxInputRunes:  preferences.GetInt("summary.maxInputRunes", 6000),
		SystemPrompt:   preferences.GetString("summary.systemPrompt", defaultSystemPrompt),
		TimeoutSeconds: preferences.GetInt("summary.timeoutSeconds", 60),
	}
}

// Generate 调用 LLM 生成摘要。内容不足 MinLength 字时返回空字符串。
func Generate(content string, cfg Config) (string, error) {
	if cfg.APIKey == "" {
		return "", fmt.Errorf("summary api key not configured")
	}

	runes := []rune(content)
	if len(runes) < cfg.MinLength {
		return "", nil
	}
	if len(runes) > cfg.MaxInputRunes {
		content = string(runes[:cfg.MaxInputRunes])
	}

	systemPrompt := cfg.SystemPrompt
	if systemPrompt == "" {
		systemPrompt = defaultSystemPrompt
	}

	payload := map[string]any{
		"model": cfg.Model,
		"messages": []map[string]string{
			{
				"role":    "system",
				"content": systemPrompt,
			},
			{"role": "user", "content": content},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal summary payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, cfg.BaseURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create summary request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("summary api request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("summary api status %d", resp.StatusCode)
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode summary response: %w", err)
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("summary api returned no choices")
	}

	return strings.TrimSpace(result.Choices[0].Message.Content), nil
}