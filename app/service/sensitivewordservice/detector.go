package sensitivewordservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/leancodebox/GooseForum/app/models/forum/pageConfig"
)

type Item struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

var detectorClient = &http.Client{
	Timeout:       3 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func CheckItems(ctx context.Context, config pageConfig.SensitiveWordConfig, items ...Item) (map[string]Result, error) {
	if len(items) == 0 {
		return nil, errors.New("empty moderation request")
	}
	results := make(map[string]Result, len(items))
	for _, item := range items {
		if _, exists := results[item.Key]; exists || item.Key == "" {
			return nil, errors.New("invalid moderation request key")
		}
		results[item.Key] = Result{Content: item.Text}
	}
	switch config.Provider {
	case "", "local":
		for _, item := range items {
			results[item.Key] = Check(item.Text)
		}
		return results, nil
	case "external":
	default:
		return nil, errors.New("unknown moderation provider")
	}
	data, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.URL, bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("invalid moderation URL")
	}
	req.Header.Set("Content-Type", "application/json")
	if token := config.Token; token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := detectorClient.Do(req)
	if err != nil {
		return nil, errors.New("moderation request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("moderation HTTP status %d", resp.StatusCode)
	}
	const maxBytes = 64 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(body) > maxBytes {
		return nil, errors.New("invalid moderation response body")
	}
	var decisions []struct {
		Key      string `json:"key"`
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(body, &decisions); err != nil || len(decisions) != len(items) {
		return nil, errors.New("invalid moderation response array")
	}
	seen := make(map[string]bool, len(items))
	for _, d := range decisions {
		result, ok := results[d.Key]
		if !ok || seen[d.Key] {
			return nil, errors.New("invalid moderation response key")
		}
		seen[d.Key] = true
		switch d.Decision {
		case "pass":
			result.Passed = true
		case "sensitive":
			result.Reason = d.Reason
		default:
			return nil, errors.New("invalid moderation decision")
		}
		results[d.Key] = result
	}
	return results, nil
}
