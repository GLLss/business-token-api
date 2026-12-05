package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Environment          string
	HTTPPort             int
	WorkerInterval       time.Duration
	ReconcileInterval    time.Duration
	ShutdownWait         time.Duration
	PostgresURL          string
	RedisURL             string
	MQURL                string
	UpstreamBaseURL      string
	UpstreamAPIKey       string
	UpstreamTimeout      time.Duration
	RateLimitPerMinute   int
	LogLevel             string
	InternalEventsToken  string
	ChannelEncryptionKey string
}

func Load() (*Config, error) {
	cfg := &Config{
		Environment:          getenv("APP_ENV", "local"),
		HTTPPort:             getenvInt("HTTP_PORT", 8080),
		WorkerInterval:       getenvDuration("WORKER_INTERVAL", 5*time.Second),
		ReconcileInterval:    getenvDuration("RECONCILE_INTERVAL", time.Hour),
		ShutdownWait:         getenvDuration("SHUTDOWN_WAIT", 30*time.Second),
		PostgresURL:          getenv("POSTGRES_URL", "postgres://token:token@localhost:5432/token_gateway?sslmode=disable"),
		RedisURL:             getenv("REDIS_URL", "redis://localhost:6379"),
		MQURL:                getenv("MQ_URL", "localhost:9092"),
		UpstreamBaseURL:      getenv("UPSTREAM_BASE_URL", "https://api.openai.com"),
		UpstreamAPIKey:       getenv("UPSTREAM_API_KEY", ""),
		UpstreamTimeout:      getenvDuration("UPSTREAM_TIMEOUT", 30*time.Second),
		RateLimitPerMinute:   getenvInt("RATE_LIMIT_PER_MINUTE", 60),
		LogLevel:             getenv("LOG_LEVEL", "info"),
		InternalEventsToken:  getenv("INTERNAL_EVENTS_TOKEN", ""),
		ChannelEncryptionKey: getenv("CHANNEL_ENCRYPTION_KEY", "development-channel-key-change-me"),
	}

	if cfg.HTTPPort <= 0 || cfg.HTTPPort > 65535 {
		return nil, fmt.Errorf("HTTP_PORT must be between 1 and 65535, got %d", cfg.HTTPPort)
	}
	if cfg.WorkerInterval <= 0 {
		return nil, fmt.Errorf("WORKER_INTERVAL must be positive")
	}
	if cfg.ReconcileInterval <= 0 {
		return nil, fmt.Errorf("RECONCILE_INTERVAL must be positive")
	}
	if cfg.ShutdownWait <= 0 {
		return nil, fmt.Errorf("SHUTDOWN_WAIT must be positive")
	}
	if cfg.UpstreamTimeout <= 0 {
		return nil, fmt.Errorf("UPSTREAM_TIMEOUT must be positive")
	}
	if cfg.Environment == "production" && cfg.ChannelEncryptionKey == "development-channel-key-change-me" {
		return nil, fmt.Errorf("CHANNEL_ENCRYPTION_KEY must be configured in production")
	}
	if cfg.RateLimitPerMinute <= 0 {
		return nil, fmt.Errorf("RATE_LIMIT_PER_MINUTE must be positive")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	if value, exists := os.LookupEnv(key); exists {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return fallback
		}
		return parsed
	}
	return fallback
}

func getenvDuration(key string, fallback time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		parsed, err := time.ParseDuration(value)
		if err != nil {
			return fallback
		}
		return parsed
	}
	return fallback
}
