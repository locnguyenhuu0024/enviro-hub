package config

import (
	"errors"
	"os"
)

type Telegram struct {
	BotToken string
	ChatID   string
	BaseURL  string
}

func (t Telegram) Configured() bool {
	return t.BotToken != "" && t.ChatID != ""
}

func LoadTelegram() (Telegram, error) {
	cfg := Telegram{
		BotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		ChatID:   os.Getenv("TELEGRAM_CHAT_ID"),
		BaseURL:  os.Getenv("TELEGRAM_API_BASE_URL"),
	}
	switch {
	case cfg.BotToken == "" && cfg.ChatID != "":
		return Telegram{}, errors.New("TELEGRAM_BOT_TOKEN is required")
	case cfg.BotToken != "" && cfg.ChatID == "":
		return Telegram{}, errors.New("TELEGRAM_CHAT_ID is required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.telegram.org"
	}
	return cfg, nil
}
