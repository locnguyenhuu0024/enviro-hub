package config

import (
	"errors"
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL string
	LogLevel    slog.Level
}

type MQTT struct {
	URL, Username, Password string
}

func Load() (Config, error) {
	cfg := Config{DatabaseURL: os.Getenv("DATABASE_URL")}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if level := os.Getenv("LOG_LEVEL"); level != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
			return Config{}, errors.New("invalid LOG_LEVEL")
		}
	}
	return cfg, nil
}

func LoadMQTT() (MQTT, error) {
	cfg := MQTT{URL: os.Getenv("MQTT_URL"), Username: os.Getenv("MQTT_USERNAME")}
	if cfg.URL == "" {
		cfg.URL = "tcp://127.0.0.1:1883"
	}
	if cfg.Username == "" {
		cfg.Username = "svc-backend"
	}
	if file := os.Getenv("MQTT_PASSWORD_FILE"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return MQTT{}, errors.New("read MQTT_PASSWORD_FILE failed")
		}
		cfg.Password = strings.TrimRight(string(data), "\r\n")
	} else {
		cfg.Password = os.Getenv("MQTT_PASSWORD")
	}
	return cfg, nil
}
