// Package telegram implements the private-chat interface using go-telegram/bot.
package telegram

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
)

// Run polls Telegram until cancellation or a permanent setup error.
func Run(ctx context.Context, token string, logger *slog.Logger, users LanguageStore, wallets *service.WalletService, balances *service.BalanceService) error {
	client := &http.Client{
		Timeout:       40 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return run(ctx, token, logger, client, users, wallets, balances)
}

func run(parent context.Context, token string, logger *slog.Logger, client *http.Client, users LanguageStore, wallets *service.WalletService, balances *service.BalanceService) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)

	// Raw library errors can include the token, message text or chat IDs.
	onError := func(err error) {
		switch {
		case errors.Is(err, bot.ErrorUnauthorized), errors.Is(err, bot.ErrorNotFound):
			cancel(errors.New("Telegram rejected the token, check TELEGRAM_BOT_TOKEN"))
		case errors.Is(err, bot.ErrorConflict):
			cancel(errors.New("Telegram polling conflict, check for another instance or an active webhook"))
		case ctx.Err() == nil:
			logger.Warn("Telegram polling failed, retrying")
		}
	}
	b, err := bot.New(token,
		bot.WithSkipGetMe(),
		bot.WithHTTPClient(26*time.Second, client),
		bot.WithAllowedUpdates(bot.AllowedUpdates{"message", "callback_query"}),
		bot.WithErrorsHandler(onError),
		bot.WithDefaultHandler(func(context.Context, *bot.Bot, *models.Update) {}),
		// Dispatch in arrival order. The queues below parallelize separate chats.
		bot.WithNotAsyncHandlers(),
	)
	if err != nil {
		return errors.New("cannot initialize Telegram bot")
	}
	h := &handlers{logger: logger, users: users, wallets: wallets, balances: balances}
	queues := newQueues(ctx)
	h.register(b, queues)
	logger.Info("Starting Telegram long polling")
	b.Start(ctx)
	queues.close()
	if parent.Err() != nil {
		return nil
	}
	return context.Cause(ctx)
}
