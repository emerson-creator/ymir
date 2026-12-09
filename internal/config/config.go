// Package config loads Ymir's runtime configuration from environment variables.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	Workers     int
	DataDir     string
	ProxyAddr   string
	AppsDomain  string
	SecretKey   []byte // 32 bytes, encrypts environment variables at rest
}

// Load reads configuration from the environment, applying defaults where safe.
func Load() (Config, error) {
	workers, err := getenvInt("YMIR_WORKERS", 2)
	if err != nil {
		return Config{}, err
	}

	secretKey, err := base64.StdEncoding.DecodeString(os.Getenv("YMIR_SECRET_KEY"))
	if err != nil || len(secretKey) != 32 {
		return Config{}, errors.New("YMIR_SECRET_KEY must be 32 random bytes, base64-encoded " +
			"(generate one with: openssl rand -base64 32)")
	}

	cfg := Config{
		HTTPAddr:    getenv("YMIR_HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("YMIR_DATABASE_URL"),
		Workers:     workers,
		DataDir:     getenv("YMIR_DATA_DIR", "./data"),
		ProxyAddr:   getenv("YMIR_PROXY_ADDR", ":8000"),
		AppsDomain:  getenv("YMIR_APPS_DOMAIN", "ymir.localhost"),
		SecretKey:   secretKey,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("YMIR_DATABASE_URL is required")
	}
	if cfg.Workers < 1 {
		return Config{}, errors.New("YMIR_WORKERS must be at least 1")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) (int, error) {
	v := getenv(key, "")
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return n, nil
}