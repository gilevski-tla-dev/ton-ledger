// Package config reads and validates the application's startup settings.
package config

import (
	"errors"
	"log/slog"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Environment       string
	LogLevel          slog.Level
	MaxWalletsPerUser int
	DefaultSpamFilter string
}

// Load reads an optional .env file without modifying the process environment.
func Load() (Config, error) {
	file, err := godotenv.Read(".env")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		// Parser errors can contain the entire line, including credentials.
		return Config{}, errors.New("cannot read .env: check permissions and syntax")
	}

	get := func(key, fallback string) string {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}
		if value, ok := file[key]; ok {
			return value
		}
		return fallback
	}

	cfg := Config{
		Environment:       get("APP_ENV", "development"),
		DefaultSpamFilter: get("DEFAULT_SPAM_FILTER", "moderate"),
	}
	switch cfg.Environment {
	case "development", "test", "production":
	default:
		return Config{}, errors.New("APP_ENV must be development, test or production")
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		return Config{}, errors.New("invalid LOG_LEVEL: use debug, info, warn or error")
	}

	cfg.MaxWalletsPerUser, err = strconv.Atoi(get("MAX_WALLETS_PER_USER", "10"))
	if err != nil || cfg.MaxWalletsPerUser < 1 {
		return Config{}, errors.New("MAX_WALLETS_PER_USER must be a positive integer")
	}

	switch cfg.DefaultSpamFilter {
	case "off", "moderate", "strict":
	default:
		return Config{}, errors.New("DEFAULT_SPAM_FILTER must be off, moderate or strict")
	}
	return cfg, nil
}
