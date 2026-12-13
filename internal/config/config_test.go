package config

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	clearSettings(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Environment:       "development",
		LogLevel:          slog.LevelInfo,
		MaxWalletsPerUser: 10,
		DefaultSpamFilter: "moderate",
	}
	if cfg != want {
		t.Fatalf("got %+v, want %+v", cfg, want)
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
		t.Fatalf("unexpected settings: %+v", cfg)
	}
}

func TestInvalidSettings(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"APP_ENV", "prodution"},
		{"LOG_LEVEL", "verbose"},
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
	for _, key := range []string{"APP_ENV", "LOG_LEVEL", "MAX_WALLETS_PER_USER", "DEFAULT_SPAM_FILTER"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}
