package config

import (
	"log/slog"
	"os"
	"strings"
	"time"
)

type Config struct {
	ServiceName       string
	Version           string
	Environment       string
	HTTPAddress       string
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	HeaderTimeout     time.Duration
	DependencyTimeout time.Duration
	PostgresURL       string
	RedisAddress      string
	RedisPassword     string
	LogLevel          slog.Level
}

func Load() Config {
	return Config{
		ServiceName:       environmentValue("LMS_SERVICE_NAME", "lms-platform-api"),
		Version:           environmentValue("LMS_SERVICE_VERSION", "development"),
		Environment:       environmentValue("LMS_ENVIRONMENT", "local"),
		HTTPAddress:       environmentValue("LMS_HTTP_ADDRESS", ":8081"),
		ReadTimeout:       durationValue("LMS_HTTP_READ_TIMEOUT", 15*time.Second),
		WriteTimeout:      durationValue("LMS_HTTP_WRITE_TIMEOUT", 30*time.Second),
		IdleTimeout:       durationValue("LMS_HTTP_IDLE_TIMEOUT", 60*time.Second),
		HeaderTimeout:     durationValue("LMS_HTTP_HEADER_TIMEOUT", 5*time.Second),
		DependencyTimeout: durationValue("LMS_DEPENDENCY_TIMEOUT", 3*time.Second),
		PostgresURL:       environmentValue("LMS_POSTGRES_URL", "postgres://lms:lms_local_only_change_me@127.0.0.1:54320/lms_v3?sslmode=disable"),
		RedisAddress:      environmentValue("LMS_REDIS_ADDRESS", "127.0.0.1:63790"),
		RedisPassword:     environmentValue("LMS_REDIS_PASSWORD", "lms_redis_local_only_change_me"),
		LogLevel:          logLevelValue(environmentValue("LMS_LOG_LEVEL", "info")),
	}
}

func environmentValue(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}

	return fallback
}

func durationValue(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}

	return duration
}

func logLevelValue(value string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
