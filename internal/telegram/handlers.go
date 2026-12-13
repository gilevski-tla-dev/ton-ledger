package telegram

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// Store is scoped to the Telegram user's private chat ID.
type Store interface {
	wallet.Store
	Language(context.Context, int64) (i18n.Language, error)
	SetLanguage(context.Context, int64, i18n.Language) error
}

// BalanceProvider receives only a public address from a verified subscription.
type BalanceProvider interface {
	Balance(ctx context.Context, address string) (wallet.NanoTON, error)
	Jettons(ctx context.Context, address string, page int) (wallet.JettonPage, error)
}

type handlers struct {
	balances BalanceProvider
	logger   *slog.Logger
	users    Store
	limit    int
	pending  sync.Map // chat ID -> *prompt
}

func (h *handlers) register(b *bot.Bot, q *queues) {
	// Accept deep links such as /start payload as well as plain commands.
	b.RegisterHandlerRegexp(bot.HandlerTypeMessageText, regexp.MustCompile(`^/start(@\w+)?(\s|$)`), ordered(q, h.start))
	b.RegisterHandlerRegexp(bot.HandlerTypeMessageText, regexp.MustCompile(`^/help(@\w+)?(\s|$)`), ordered(q, h.help))
	b.RegisterHandlerRegexp(bot.HandlerTypeMessageText, regexp.MustCompile(`^/(wallets|cancel)(@\w+)?(\s|$)`), ordered(q, h.wallets))
	b.RegisterHandlerMatchFunc(func(u *models.Update) bool {
		return u.Message != nil && u.Message.Text != "" && !strings.HasPrefix(u.Message.Text, "/")
	}, ordered(q, h.input))
	b.RegisterHandlerMatchFunc(func(u *models.Update) bool {
		return u.CallbackQuery != nil
	}, ordered(q, h.callback))
}

func ordered(q *queues, next bot.HandlerFunc) bot.HandlerFunc {
	return func(ctx context.Context, b *bot.Bot, u *models.Update) {
		var id int64
		if cb := u.CallbackQuery; cb != nil {
			id = cb.From.ID
		} else if u.Message != nil && u.Message.Chat.Type == models.ChatTypePrivate {
			id = u.Message.Chat.ID
		} else {
			return
		}
		q.submit(ctx, id, func() { next(ctx, b, u) })
	}
}

func (h *handlers) start(ctx context.Context, b *bot.Bot, u *models.Update) {
	h.show(ctx, b, u.Message.Chat.ID, 0, "menu")
}

func (h *handlers) help(ctx context.Context, b *bot.Bot, u *models.Update) {
	h.show(ctx, b, u.Message.Chat.ID, 0, "help")
}

func (h *handlers) callback(ctx context.Context, b *bot.Bot, u *models.Update) {
	cb := u.CallbackQuery
	h.deliver(ctx, "answerCallbackQuery", func() error {
		_, err := b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: cb.ID})
		return err
	})

	msg := cb.Message.Message
	if msg == nil || msg.ID == 0 || msg.Chat.Type != models.ChatTypePrivate || msg.Chat.ID != cb.From.ID {
		return
	}
	h.show(ctx, b, msg.Chat.ID, msg.ID, cb.Data)
}

func (h *handlers) show(ctx context.Context, b *bot.Bot, id int64, messageID int, action string) {
	if action != "menu" && action != "help" && action != "lang:ru" && action != "lang:en" && !walletAction.MatchString(action) {
		return
	}
	h.pending.Delete(id)
	h.display(ctx, b, id, messageID, action, nil, "")
}

func (h *handlers) display(ctx context.Context, b *bot.Bot, id int64, messageID int, action string, p *prompt, text string) {
	// A wallet card can require three paced mainnet requests.
	queryCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
	page, err := h.render(queryCtx, id, action, p, text)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			h.logger.Warn("Cannot access bot storage")
			h.send(ctx, b, id, screen{text: i18n.Unavailable})
		}
		return
	}
	var sent bool
	if messageID == 0 {
		sent = h.send(ctx, b, id, page)
	} else {
		sent = h.deliver(ctx, "editMessageText", func() error {
			_, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{ChatID: id, MessageID: messageID, Text: page.text, ParseMode: page.mode, ReplyMarkup: page.keyboard})
			return err
		})
	}
	if sent && page.prompt != nil {
		h.waitForInput(id, page.prompt)
	}
}

func (h *handlers) render(ctx context.Context, id int64, action string, p *prompt, text string) (screen, error) {
	if action == "lang:ru" || action == "lang:en" {
		lang := i18n.Language(action[len("lang:"):])
		return mainMenu(i18n.For(lang)), h.users.SetLanguage(ctx, id, lang)
	}
	lang, err := h.users.Language(ctx, id)
	if err != nil {
		return screen{}, err
	}
	t := i18n.For(lang)
	switch action {
	case "menu":
		return mainMenu(t), nil
	case "help":
		return helpMenu(t), nil
	default:
		return h.walletScreen(ctx, id, t, action, p, text)
	}
}

func (h *handlers) send(ctx context.Context, b *bot.Bot, id int64, page screen) bool {
	return h.deliver(ctx, "sendMessage", func() error {
		params := &bot.SendMessageParams{ChatID: id, Text: page.text, ParseMode: page.mode}
		if page.keyboard != nil {
			params.ReplyMarkup = page.keyboard
		}
		_, err := b.SendMessage(ctx, params)
		return err
	})
}

// Retry only explicit rate limits. Retrying an ambiguous timeout could send twice.
func (h *handlers) deliver(ctx context.Context, method string, send func() error) bool {
	if ctx.Err() != nil {
		return false
	}
	err := send()
	var rate *bot.TooManyRequestsError
	if errors.As(err, &rate) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Duration(max(1, rate.RetryAfter)) * time.Second):
			err = send()
		}
	}
	if err != nil && ctx.Err() == nil {
		h.logger.Warn("Telegram request failed", "method", method)
	}
	return err == nil
}
