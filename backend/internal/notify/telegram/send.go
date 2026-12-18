package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/config"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

type sender struct {
	config config.Telegram
	log    *slog.Logger
	client *http.Client
}

type sendResult struct {
	code       string
	retryAfter time.Duration
	permanent  bool
}

func newSender(cfg config.Telegram, log *slog.Logger) sender {
	return sender{
		config: cfg,
		log:    log,
		client: &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (s sender) send(ctx context.Context, text string) sendResult {
	result := s.post(ctx, text)
	if result.code != "" && ctx.Err() == nil {
		s.log.WarnContext(ctx, "Telegram delivery failed", "code", result.code)
	}
	return result
}

func (s sender) post(ctx context.Context, text string) sendResult {
	payload, _ := json.Marshal(struct {
		ChatID         string `json:"chat_id"`
		Text           string `json:"text"`
		DisablePreview bool   `json:"disable_web_page_preview"`
	}{s.config.ChatID, text, true})
	endpoint := strings.TrimRight(s.config.BaseURL, "/") + "/bot" + url.PathEscape(s.config.BotToken) + "/sendMessage"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return sendResult{code: "network"}
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(req)
	if err != nil {
		var networkError net.Error
		if errors.As(err, &networkError) && networkError.Timeout() {
			return sendResult{code: "timeout"}
		}
		return sendResult{code: "network"}
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode >= 200 && response.StatusCode < 300:
		return sendResult{}
	case response.StatusCode == http.StatusTooManyRequests:
		var body struct {
			Parameters struct {
				RetryAfter int64 `json:"retry_after"`
			} `json:"parameters"`
		}
		result := sendResult{code: "http_429"}
		if json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(&body) == nil && body.Parameters.RetryAfter > 0 {
			result.retryAfter = time.Duration(min(body.Parameters.RetryAfter, int64(store.TelegramMaxAge/time.Second))) * time.Second
		}
		return result
	case response.StatusCode >= 500:
		return sendResult{code: "http_5xx"}
	default:
		return sendResult{code: "http_4xx", permanent: true}
	}
}

func retryDelay(result sendResult, attempts int) time.Duration {
	if result.retryAfter > 0 {
		return result.retryAfter
	}
	backoff := [...]time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}
	if attempts >= 1 && attempts <= len(backoff) {
		return backoff[attempts-1]
	}
	return time.Hour
}
