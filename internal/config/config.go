// Package config reads and validates the application's startup settings.
package config

import (
	"errors"
	"log/slog"
	"os"
	"regexp"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	TelegramBotToken  string
	TONCenterAPIKey   string
	PostgresPassword  string
	PostgresPort      uint16
	Environment       string
	LogLevel          slog.Level
	MaxWalletsPerUser int
	DefaultSpamFilter string
}

var tokenPattern = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)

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

	port, err := strconv.ParseUint(get("POSTGRES_PORT", "5432"), 10, 16)
	if err != nil || port == 0 {
		return Config{}, errors.New("POSTGRES_PORT must be between 1 and 65535")
	}
	cfg := Config{
		PostgresPort:      uint16(port),
		PostgresPassword:  get("POSTGRES_PASSWORD", ""),
		TelegramBotToken:  get("TELEGRAM_BOT_TOKEN", ""),
		TONCenterAPIKey:   get("TONCENTER_API_KEY", ""),
		Environment:       get("APP_ENV", "development"),
		DefaultSpamFilter: get("DEFAULT_SPAM_FILTER", "moderate"),
	}
	if cfg.TelegramBotToken != "" && !tokenPattern.MatchString(cfg.TelegramBotToken) {
		return Config{}, errors.New("invalid TELEGRAM_BOT_TOKEN format")
	}
	for _, r := range cfg.TONCenterAPIKey {
		if r < 33 || r > 126 {
			return Config{}, errors.New("invalid TONCENTER_API_KEY format")
		}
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
