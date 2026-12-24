package config

import (
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	clearSettings(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		RedisAddr: "127.0.0.1:6379", PriceCacheTTL: time.Minute, PriceCacheStaleTTL: 5 * time.Minute,
		PostgresPort:      5432,
		Environment:       "development",
		LogLevel:          slog.LevelInfo,
		MaxWalletsPerUser: 10,
		DefaultSpamFilter: "moderate",
	}
	if cfg != want {
		t.Fatal("unexpected default settings")
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Chdir(t.TempDir())
	clearSettings(t)
	writeDotEnv(t, "APP_ENV=production\nLOG_LEVEL=warn\nMAX_WALLETS_PER_USER=5\nDEFAULT_SPAM_FILTER=off\n")
	t.Setenv("LOG_LEVEL", "debug")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Environment != "production" || cfg.LogLevel != slog.LevelDebug ||
		cfg.MaxWalletsPerUser != 5 || cfg.DefaultSpamFilter != "off" {
		t.Fatal("unexpected settings")
	}
}

func TestTONCenterKey(t *testing.T) {
	t.Chdir(t.TempDir())
	clearSettings(t)
	writeDotEnv(t, "TONCENTER_API_KEY=test-key\n")
	cfg, err := Load()
	if err != nil || cfg.TONCenterAPIKey != "test-key" {
		t.Fatal("could not load TON Center key")
	}
	t.Setenv("TONCENTER_API_KEY", "secret\nheader")
	if _, err := Load(); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("expected sanitized key error")
	}
}

func TestTelegramToken(t *testing.T) {
	t.Chdir(t.TempDir())
	clearSettings(t)
	writeDotEnv(t, "TELEGRAM_BOT_TOKEN=1234:test_token-A\n")
	cfg, err := Load()
	if err != nil || cfg.TelegramBotToken != "1234:test_token-A" {
		t.Fatal("could not load token from .env")
	}
	t.Setenv("TELEGRAM_BOT_TOKEN", "private-value/path")
	_, err = Load()
	if err == nil || strings.Contains(err.Error(), "private-value") {
		t.Fatal("expected a sanitized token error")
	}
}

func TestInvalidSettings(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"APP_ENV", "prodution"},
		{"REDIS_ADDR", "bad"}, {"REDIS_DB", "-1"}, {"PRICE_CACHE_TTL", "0s"}, {"PRICE_CACHE_STALE_TTL", "59s"}, {"TONAPI_API_KEY", "x\nfoo"},
		{"LOG_LEVEL", "verbose"},
		{"POSTGRES_PORT", "0"},
		{"POSTGRES_PORT", "65536"},
		{"POSTGRES_PORT", "abc"},
		{"MAX_WALLETS_PER_USER", "0"},
		{"MAX_WALLETS_PER_USER", "-1"},
		{"MAX_WALLETS_PER_USER", "ten"},
		{"DEFAULT_SPAM_FILTER", "unknown"},
	} {
		t.Run(tc.key+"_"+tc.value, func(t *testing.T) {
			t.Chdir(t.TempDir())
			clearSettings(t)
			t.Setenv(tc.key, tc.value)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("expected an error naming %s, got %v", tc.key, err)
			}
		})
	}
}

func TestMalformedFileDoesNotLeakSecrets(t *testing.T) {
	t.Chdir(t.TempDir())
	writeDotEnv(t, "!not a key = private-value\n")
	_, err := Load()
	if err == nil || strings.Contains(err.Error(), "private-value") {
		t.Fatal("expected a sanitized configuration error")
	}
}

func writeDotEnv(t *testing.T, data string) {
	t.Helper()
	if err := os.WriteFile(".env", []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func clearSettings(t *testing.T) {
	t.Helper()
	for _, key := range []string{"TONAPI_API_KEY", "REDIS_ADDR", "REDIS_DB", "REDIS_PASSWORD", "PRICE_CACHE_TTL", "PRICE_CACHE_STALE_TTL", "APP_ENV", "LOG_LEVEL", "MAX_WALLETS_PER_USER", "DEFAULT_SPAM_FILTER", "TELEGRAM_BOT_TOKEN", "TONCENTER_API_KEY", "POSTGRES_PORT", "POSTGRES_PASSWORD"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLocalPostgresSettings(t *testing.T) {
	t.Chdir(t.TempDir())
	clearSettings(t)
	writeDotEnv(t, "POSTGRES_PORT=5444\nPOSTGRES_PASSWORD=private-value\n")
	t.Setenv("POSTGRES_PORT", "5445")
	cfg, err := Load()
	if err != nil || cfg.PostgresPort != 5445 || cfg.PostgresPassword != "private-value" {
		t.Fatal("unexpected postgres settings")
	}
}

func TestPriceSettings(t *testing.T) {
	t.Chdir(t.TempDir())
	clearSettings(t)
	writeDotEnv(t, "REDIS_ADDR=127.0.0.1:6380\nREDIS_PASSWORD=example\nREDIS_DB=2\nTONAPI_API_KEY=example-key\nPRICE_CACHE_TTL=10s\nPRICE_CACHE_STALE_TTL=1m\n")
	t.Setenv("PRICE_CACHE_TTL", "30s")
	cfg, err := Load()
	if err != nil || cfg.PriceCacheTTL != 30*time.Second || cfg.PriceCacheStaleTTL != time.Minute || cfg.RedisDB != 2 || cfg.RedisPassword != "example" || cfg.RedisAddr != "127.0.0.1:6380" || cfg.TONAPIKey != "example-key" {
		t.Fatal("price settings not applied")
	}
}
