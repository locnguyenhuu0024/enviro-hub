package config

import (
	"errors"
	"os"
)

type HTTP struct {
	Addr     string
	APIToken string
}

func LoadHTTP() (HTTP, error) {
	cfg := HTTP{Addr: os.Getenv("HTTP_ADDR"), APIToken: os.Getenv("API_TOKEN")}
	if cfg.APIToken == "" {
		return HTTP{}, errors.New("API_TOKEN is required")
	}
	if cfg.Addr == "" {
		cfg.Addr = ":8080"
	}
	return cfg, nil
}
