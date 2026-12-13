package telegram

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
)

// Preferences is scoped to the Telegram user's private chat ID.
type Preferences interface {
	Language(context.Context, int64) (i18n.Language, error)
	SetLanguage(context.Context, int64, i18n.Language) error
}

type handlers struct {
	logger *slog.Logger
	users  Preferences
}

func (h *handlers) register(b *bot.Bot, q *queues) {
	// Accept deep links such as /start payload as well as plain commands.
	b.RegisterHandlerRegexp(bot.HandlerTypeMessageText, regexp.MustCompile(`^/start(@\w+)?(\s|$)`), ordered(q, h.start))
	b.RegisterHandlerRegexp(bot.HandlerTypeMessageText, regexp.MustCompile(`^/help(@\w+)?(\s|$)`), ordered(q, h.help))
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
	queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	var lang i18n.Language
	var err error
	switch action {
	case "lang:ru", "lang:en":
		lang = i18n.Language(action[len("lang:"):])
		err = h.users.SetLanguage(queryCtx, id, lang)
	case "menu", "help":
		lang, err = h.users.Language(queryCtx, id)
	default:
		cancel()
		return
	}
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			h.logger.Warn("Cannot access user preferences")
			h.send(ctx, b, id, screen{text: i18n.Unavailable})
		}
		return
	}
	t := i18n.For(lang)
	page := mainMenu(t)
	if action == "help" {
		page = helpMenu(t)
	}
	if messageID == 0 {
		h.send(ctx, b, id, page)
		return
	}
	h.deliver(ctx, "editMessageText", func() error {
		_, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{
			ChatID: id, MessageID: messageID, Text: page.text, ReplyMarkup: page.keyboard,
		})
		return err
	})
}

func (h *handlers) send(ctx context.Context, b *bot.Bot, id int64, page screen) {
	h.deliver(ctx, "sendMessage", func() error {
		params := &bot.SendMessageParams{ChatID: id, Text: page.text}
		if page.keyboard != nil {
			params.ReplyMarkup = page.keyboard
		}
		_, err := b.SendMessage(ctx, params)
		return err
	})
}

// Retry only explicit rate limits. Retrying an ambiguous timeout could send twice.
func (h *handlers) deliver(ctx context.Context, method string, send func() error) {
	if ctx.Err() != nil {
		return
	}
	err := send()
	var rate *bot.TooManyRequestsError
	if errors.As(err, &rate) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(max(1, rate.RetryAfter)) * time.Second):
			err = send()
		}
	}
	if err != nil && ctx.Err() == nil {
		h.logger.Warn("Telegram request failed", "method", method)
	}
}
