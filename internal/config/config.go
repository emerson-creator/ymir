// Package config loads Ymir's runtime configuration from environment variables.
package config

import (
	"errors"
	"os"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
}

// Load reads configuration from the environment, applying defaults where safe.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:    getenv("YMIR_HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("YMIR_DATABASE_URL"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("YMIR_DATABASE_URL is required")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}