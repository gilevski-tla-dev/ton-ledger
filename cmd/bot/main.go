package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/cache"
	"github.com/gilevski-tla-dev/ton-ledger/internal/config"
	"github.com/gilevski-tla-dev/ton-ledger/internal/miniapp"
	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/storage"
	"github.com/gilevski-tla-dev/ton-ledger/internal/telegram"
	"github.com/gilevski-tla-dev/ton-ledger/internal/tonapi"
	"github.com/gilevski-tla-dev/ton-ledger/internal/toncenter"
)

func main() {
	check := flag.Bool("check", false, "validate configuration offline and exit")
	migrate := flag.Bool("migrate", false, "apply pending migrations without starting Telegram")
	web := flag.String("web", "", "serve the Mini App and API at this address, e.g. 127.0.0.1:8080")
	flag.Parse()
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
	if *check {
		logger.Info("Configuration valid. Offline check complete.")
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, cfg, logger, *migrate, *web)
	stop()
	if err != nil {
		slog.Error("Application stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config, logger *slog.Logger, migrateOnly bool, web string) error {
	if !migrateOnly && cfg.TelegramBotToken == "" {
		return errors.New("set TELEGRAM_BOT_TOKEN in .env to start the bot, or run make config-check")
	}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	store, err := storage.Open(startup, cfg.PostgresPort, cfg.PostgresPassword)
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.Migrate(startup); err != nil {
		return err
	}
	cancel()
	logger.Info("Database ready")
	if migrateOnly {
		return nil
	}

	redis := cache.NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cfg.PriceCacheTTL, cfg.PriceCacheStaleTTL)
	defer redis.Close()
	sharedCache := cache.NewFallback(redis)
	tonPrices := service.NewPriceService(ton.Mainnet, tonapi.New(cfg.TONAPIKey), sharedCache, cfg.PriceCacheTTL, cfg.PriceCacheStaleTTL)
	registry, err := blockchain.NewRegistry(
		blockchain.Entry{Provider: ton.New(toncenter.New(cfg.TONCenterAPIKey)), Prices: tonPrices},
	)
	if err != nil {
		return err
	}
	wallets := service.NewWalletService(store, cfg.MaxWalletsPerUser, registry)
	balances := service.NewBalanceService(wallets)
	group, ctx := errgroup.WithContext(ctx)
	if web != "" {
		group.Go(func() error {
			return miniapp.Serve(ctx, web, miniapp.Handler(cfg.TelegramBotToken, wallets, balances))
		})
	}
	group.Go(func() error {
		return telegram.Run(ctx, cfg.TelegramBotToken, logger, store, wallets, balances)
	})
	return group.Wait()
}
