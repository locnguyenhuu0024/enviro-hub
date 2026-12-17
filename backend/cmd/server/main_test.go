package main

import (
	"context"
	"io"
	"testing"
)

func TestServeRequiresAPIToken(t *testing.T) {
	t.Setenv("API_TOKEN", "")
	err := run(context.Background(), []string{"serve"}, io.Discard, io.Discard)
	if err == nil || err.Error() != "API_TOKEN is required" {
		t.Fatalf("serve without API_TOKEN returned %v", err)
	}
}

func TestTask06REDHalfConfiguredTelegram(t *testing.T) {
	t.Setenv("API_TOKEN", "test-api-token")
	t.Setenv("DATABASE_URL", "")
	for _, tc := range []struct{ token, chat, missing string }{
		{"test-token", "", "TELEGRAM_CHAT_ID"},
		{"", "test-chat", "TELEGRAM_BOT_TOKEN"},
	} {
		t.Run(tc.missing, func(t *testing.T) {
			t.Setenv("TELEGRAM_BOT_TOKEN", tc.token)
			t.Setenv("TELEGRAM_CHAT_ID", tc.chat)
			err := run(context.Background(), []string{"serve"}, io.Discard, io.Discard)
			if err == nil || err.Error() != tc.missing+" is required" {
				t.Errorf("serve should reject half-configured Telegram and identify %s", tc.missing)
			}
		})
	}
}
