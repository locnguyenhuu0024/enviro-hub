package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/config"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

func TestNetworkErrorsUseSafeCodes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Close()
	cfg := config.Telegram{BaseURL: server.URL, BotToken: "fake-credential-123", ChatID: "fake-recipient-456"}
	var logs bytes.Buffer
	w := newSender(cfg, slog.New(slog.NewTextHandler(&logs, nil)))
	result := w.send(context.Background(), "[EnviroHub] test")
	if result.code != "network" {
		t.Errorf("code = %q, want network", result.code)
	}
	for _, secret := range []string{cfg.BotToken, cfg.ChatID, cfg.BaseURL} {
		if strings.Contains(result.code, secret) || strings.Contains(logs.String(), secret) {
			t.Error("transport output contains a credential or URL")
		}
	}
}

func TestWorkerDoesNotRetryEarly(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"parameters":{"retry_after":7}}`))
		}
	}))
	defer server.Close()
	now := time.Date(2026, 12, 17, 7, 30, 0, 0, time.UTC)
	outbox := &testOutbox{row: store.TelegramDelivery{Kind: "test", CreatedAt: now, Status: "pending"}}
	w := New(outbox, config.Telegram{BaseURL: server.URL, BotToken: "fake-token", ChatID: "fake-chat"}, slog.Default())
	w.now = func() time.Time { return now }
	w.drain(context.Background())
	if outbox.result.Status != "pending" || !outbox.result.NextAttemptAt.Equal(now.Add(7*time.Second)) {
		t.Fatalf("retry result = %+v", outbox.result)
	}
	now = now.Add(6 * time.Second)
	w.drain(context.Background())
	if requests.Load() != 1 {
		t.Fatal("retried before retry_after")
	}
	now = now.Add(time.Second)
	w.drain(context.Background())
	if requests.Load() != 2 || outbox.result.Status != "sent" {
		t.Fatal("expected one retry and successful delivery")
	}
}

type testOutbox struct {
	row    store.TelegramDelivery
	result store.TelegramDeliveryResult
}

func (o *testOutbox) ClaimTelegramDelivery(_ context.Context, now time.Time, configured bool) (*store.TelegramDelivery, error) {
	if o.row.Status != "pending" || now.Before(o.result.NextAttemptAt) {
		return nil, nil
	}
	if !configured {
		o.row.Status = "suppressed"
		return nil, nil
	}
	o.row.Status = "sending"
	o.row.Attempts++
	return &o.row, nil
}

func (o *testOutbox) FinishTelegramDelivery(_ context.Context, _ store.TelegramDelivery, result store.TelegramDeliveryResult) error {
	o.result = result
	o.row.Status = result.Status
	return nil
}

func TestDeliveryLimits(t *testing.T) {
	now := time.Now().UTC()
	for index, delay := range []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, time.Hour} {
		row := store.TelegramDelivery{Attempts: index + 1, CreatedAt: now}
		got := deliveryResult(row, sendResult{code: "http_5xx"}, now)
		if got.Status != "pending" || !got.NextAttemptAt.Equal(now.Add(delay)) {
			t.Errorf("retry %d = %+v", row.Attempts, got)
		}
	}
	for _, tc := range []struct {
		row    store.TelegramDelivery
		result sendResult
	}{
		{store.TelegramDelivery{Attempts: 10, CreatedAt: now}, sendResult{code: "network"}},
		{store.TelegramDelivery{Attempts: 2, CreatedAt: now.Add(-24 * time.Hour)}, sendResult{code: "http_5xx"}},
		{store.TelegramDelivery{Attempts: 1, CreatedAt: now}, sendResult{code: "http_4xx", permanent: true}},
	} {
		if got := deliveryResult(tc.row, tc.result, now); got.Status != "failed" || got.Code != tc.result.code {
			t.Errorf("terminal retry = %+v", got)
		}
	}
}

func TestRetryAfterAndPlainText(t *testing.T) {
	requests := make(chan map[string]any, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/botfake-token/sendMessage" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected request method, path, or content type")
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error("invalid Telegram body")
		}
		requests <- payload
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"ok":false,"parameters":{"retry_after":7}}`))
	}))
	defer server.Close()
	w := newSender(config.Telegram{BaseURL: server.URL, BotToken: "fake-token", ChatID: "fake-chat"}, slog.Default())
	result := w.send(context.Background(), "[EnviroHub] Tin nhắn thử")
	if result.code != "http_429" || retryDelay(result, 1) != 7*time.Second {
		t.Errorf("code = %q, delay = %s", result.code, retryDelay(result, 1))
	}
	select {
	case payload := <-requests:
		if len(payload) != 3 || payload["chat_id"] != "fake-chat" || payload["text"] != "[EnviroHub] Tin nhắn thử" || payload["disable_web_page_preview"] != true {
			t.Error("unexpected Telegram body")
		}
	default:
		t.Error("expected a Telegram request")
	}
}
