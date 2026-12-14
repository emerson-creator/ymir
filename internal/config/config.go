// Package config loads Ymir's runtime configuration from environment variables.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	Workers     int
	DataDir     string
	ProxyAddr   string
	AppsDomain  string
	SecretKey   []byte // 32 bytes, encrypts environment variables at rest

	// DockerNetwork, when set, attaches app containers to this network and
	// the proxy reaches them by container name. Use it when Ymir itself runs
	// in a container. Empty: app ports are published on 127.0.0.1 instead.
	DockerNetwork string

	// How often workers look for queued deployments and the proxy re-reads
	// its routes when nothing told them to. Both query the database, so keep
	// them long with a database that sleeps when idle (like Neon).
	PollInterval  time.Duration
	RoutesRefresh time.Duration

	// AppsHTTPS: a TLS-terminating proxy (Nginx) sits in front of Ymir's
	// proxy, so app URLs are https://<name>.<domain> with no port.
	AppsHTTPS bool

	// Resource limits for every app container. "none" disables one.
	AppMemory string // YMIR_APP_MEMORY, e.g. "512m"
	AppCPUs   string // YMIR_APP_CPUS, e.g. "0.5"
	AppPids   int    // YMIR_APP_PIDS
}

// Load reads configuration from the environment, applying defaults where safe.
func Load() (Config, error) {
	workers, err := getenvInt("YMIR_WORKERS", 2)
	if err != nil {
		return Config{}, err
	}
	poll, err := getenvDuration("YMIR_POLL_INTERVAL", 2*time.Second)
	if err != nil {
		return Config{}, err
	}
	refresh, err := getenvDuration("YMIR_ROUTES_REFRESH", 30*time.Second)
	if err != nil {
		return Config{}, err
	}

	memory, err := memoryLimit(getenv("YMIR_APP_MEMORY", "512m"))
	if err != nil {
		return Config{}, err
	}
	cpus, err := cpuLimit(getenv("YMIR_APP_CPUS", "1"))
	if err != nil {
		return Config{}, err
	}
	pids, err := getenvInt("YMIR_APP_PIDS", 512)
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

		DockerNetwork: os.Getenv("YMIR_DOCKER_NETWORK"),
		PollInterval:  poll,
		RoutesRefresh: refresh,
		AppsHTTPS:     os.Getenv("YMIR_APPS_HTTPS") == "true",

		AppMemory: memory,
		AppCPUs:   cpus,
		AppPids:   pids,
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

// getenvDuration parses values like "2s", "15m" or "1h".
func getenvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := getenv(key, "")
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration like 30s or 15m", key)
	}
	return d, nil
}

// Docker memory sizes: a number with an optional unit (b, k, m, g).
var memoryPattern = regexp.MustCompile(`^[0-9]+[bkmgBKMG]?$`)

// memoryLimit validates YMIR_APP_MEMORY. "none" means no limit ("").
func memoryLimit(v string) (string, error) {
	if v == "none" {
		return "", nil
	}
	if !memoryPattern.MatchString(v) {
		return "", fmt.Errorf("YMIR_APP_MEMORY must look like 256m or 1g, got %q", v)
	}
	return v, nil
}

// cpuLimit validates YMIR_APP_CPUS. "none" means no limit ("").
func cpuLimit(v string) (string, error) {
	if v == "none" {
		return "", nil
	}
	if n, err := strconv.ParseFloat(v, 64); err != nil || n <= 0 {
		return "", fmt.Errorf("YMIR_APP_CPUS must be a positive number like 0.5, got %q", v)
	}
	return v, nil
}
