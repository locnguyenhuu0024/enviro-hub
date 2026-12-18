package config

import (
	"errors"
	"net/netip"
	"os"
	"strings"
)

type HTTP struct {
	Addr           string
	APIToken       string
	AllowedOrigins []string
	TrustedProxies []netip.Prefix
	WebDir         string
}

func LoadHTTP() (HTTP, error) {
	cfg := HTTP{Addr: os.Getenv("HTTP_ADDR"), APIToken: os.Getenv("API_TOKEN")}
	if cfg.APIToken == "" {
		return HTTP{}, errors.New("API_TOKEN is required")
	}
	if cfg.Addr == "" {
		cfg.Addr = ":8080"
	}
	cfg.WebDir = os.Getenv("WEB_DIR")
	for _, origin := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, origin)
		}
	}
	for _, value := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return HTTP{}, errors.New("TRUSTED_PROXY_CIDRS must contain valid CIDR ranges")
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, prefix)
	}
	return cfg, nil
}
