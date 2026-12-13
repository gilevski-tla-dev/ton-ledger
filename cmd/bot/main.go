package main

import (
	"log/slog"
	"os"

	"github.com/gilevski-tla-dev/ton-ledger/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("Configuration failed", "error", err)
		os.Exit(1)
	}

	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var handler slog.Handler = slog.NewTextHandler(os.Stdout, opts)
	if cfg.Environment == "production" {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	logger := slog.New(handler).With("app", "ton-ledger", "env", cfg.Environment)
	logger.Debug("Loaded wallet defaults",
		"max_wallets_per_user", cfg.MaxWalletsPerUser,
		"spam_filter", cfg.DefaultSpamFilter)
	logger.Info("Configuration valid. Telegram monitoring is not enabled yet.")
}
