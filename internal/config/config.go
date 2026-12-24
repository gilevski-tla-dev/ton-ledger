// Package config reads and validates the application's startup settings.
package config

import (
	"errors"
	"log/slog"
	"net"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	TONAPIKey          string
	RedisAddr          string
	RedisPassword      string
	RedisDB            int
	PriceCacheTTL      time.Duration
	PriceCacheStaleTTL time.Duration
	TelegramBotToken   string
	TONCenterAPIKey    string
	PostgresPassword   string
	PostgresPort       uint16
	Environment        string
	LogLevel           slog.Level
	MaxWalletsPerUser  int
	DefaultSpamFilter  string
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
		TONAPIKey:         get("TONAPI_API_KEY", ""),
		RedisAddr:         get("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:     get("REDIS_PASSWORD", ""),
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
	for name, key := range map[string]string{"TONCENTER_API_KEY": cfg.TONCenterAPIKey, "TONAPI_API_KEY": cfg.TONAPIKey} {
		for _, r := range key {
			if r < 33 || r > 126 {
				return Config{}, errors.New("invalid " + name + " format")
			}
		}
	}
	host, portText, err := net.SplitHostPort(cfg.RedisAddr)
	redisPort, portErr := strconv.ParseUint(portText, 10, 16)
	if err != nil || host == "" || portErr != nil || redisPort == 0 {
		return Config{}, errors.New("invalid REDIS_ADDR")
	}
	cfg.RedisDB, err = strconv.Atoi(get("REDIS_DB", "0"))
	if err != nil || cfg.RedisDB < 0 {
		return Config{}, errors.New("REDIS_DB must be nonnegative")
	}
	cfg.PriceCacheTTL, err = time.ParseDuration(get("PRICE_CACHE_TTL", "60s"))
	if err != nil || cfg.PriceCacheTTL < time.Millisecond {
		return Config{}, errors.New("invalid PRICE_CACHE_TTL")
	}
	cfg.PriceCacheStaleTTL, err = time.ParseDuration(get("PRICE_CACHE_STALE_TTL", "5m"))
	if err != nil || cfg.PriceCacheStaleTTL < cfg.PriceCacheTTL {
		return Config{}, errors.New("PRICE_CACHE_STALE_TTL must be at least PRICE_CACHE_TTL")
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
