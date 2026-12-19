package indexnowservice

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/leancodebox/GooseForum/app/bundles/connect/dbconnect"
	"github.com/leancodebox/GooseForum/app/models/forum/indexnow"
)

const endpoint = "https://api.indexnow.org/indexnow"

// SubmitURLs 向 IndexNow 提交一组 URL。
// siteURL 形如 https://example.com，不带尾斜杠。
func SubmitURLs(siteURL string, urls []string) error {
	key := indexnow.GetIndexNowKey()
    if key == "" {
      if err := indexnow.InitIndexNowKey(dbconnect.Connect()); err != nil {
          slog.Warn("init indexnow key failed", "err", err)
      }
    key = indexnow.GetIndexNowKey()
    }
	if len(urls) == 0 {
		return nil
	}

	parsed, err := url.Parse(siteURL)
	if err != nil {
		return fmt.Errorf("parse site url: %w", err)
	}

	payload := map[string]interface{}{
		"host":        parsed.Host,
		"key":         key,
		"keyLocation": siteURL + "/" + key + ".txt",
		"urlList":     urls,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		slog.Warn("indexnow non-success status", "status", resp.StatusCode, "urls", len(urls))
		return fmt.Errorf("indexnow returned status %d", resp.StatusCode)
	}
	return nil
}

// NotifyTopic 异步推送单个主题 URL，供事件处理器调用。
func NotifyTopic(siteURL, topicURL string) {
	go func() {
		if err := SubmitURLs(siteURL, []string{topicURL}); err != nil {
			slog.Error("indexnow submit failed", "url", topicURL, "err", err)
			return
		}
		slog.Info("indexnow submitted", "url", topicURL)
	}()
}