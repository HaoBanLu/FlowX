package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Environment string
	ServiceName string
	HTTPAddr    string
	PostgresDSN string
	JWTSecret   string
	JWTIssuer   string
	JWTExpiry   time.Duration
}

func Load(service string) (Config, error) {
	jwtSecret, err := secret("FLOWX_JWT_SECRET")
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Environment: value("FLOWX_ENV", "development"),
		ServiceName: service,
		HTTPAddr:    value("FLOWX_HTTP_ADDR", ":8080"),
		PostgresDSN: os.Getenv("FLOWX_POSTGRES_DSN"),
		JWTSecret:   jwtSecret,
		JWTIssuer:   value("FLOWX_JWT_ISSUER", "flowx"),
		JWTExpiry:   30 * 24 * time.Hour,
	}
	if service == "control-api" && cfg.PostgresDSN == "" {
		return Config{}, errors.New("FLOWX_POSTGRES_DSN is required")
	}
	if service == "control-api" && len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("FLOWX_JWT_SECRET must contain at least 32 bytes")
	}
	if service == "control-api" && cfg.Environment == "production" {
		dataKey, err := secret("FLOWX_DATA_KEY")
		if err != nil {
			return Config{}, err
		}
		if len(dataKey) < 32 || dataKey == cfg.JWTSecret {
			return Config{}, errors.New("FLOWX_DATA_KEY must be an independent secret of at least 32 bytes in production")
		}
	}
	return cfg, nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func secret(key string) (string, error) {
	if path := os.Getenv(key + "_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s_FILE: %w", key, err)
		}
		return strings.TrimSpace(string(data)), nil
	}
	return os.Getenv(key), nil
}
