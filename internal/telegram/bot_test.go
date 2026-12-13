package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type testUsers struct {
	wallet.Store
	langs sync.Map
}

func (s *testUsers) Language(_ context.Context, id int64) (i18n.Language, error) {
	if lang, ok := s.langs.Load(id); ok {
		return lang.(i18n.Language), nil
	}
	return i18n.English, nil
}
func (s *testUsers) SetLanguage(_ context.Context, id int64, lang i18n.Language) error {
	s.langs.Store(id, lang)
	return nil
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func response(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// Test the SDK's real update routing and outbound requests without credentials.
func TestConversation(t *testing.T) {
	type call struct {
		method, chat, message, text, markup, callback string
	}
	got := make(chan call, 32)
	client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if err := req.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("invalid SDK request: %v", err)
			return response(400, `{"ok":false,"error_code":400}`)
		}
		field := req.FormValue
		method := path.Base(req.URL.Path)
		got <- call{method, field("chat_id"), field("message_id"), field("text"), field("reply_markup"), field("callback_query_id")}
		if method == "answerCallbackQuery" {
			return response(200, `{"ok":true,"result":true}`)
		}
		return response(200, `{"ok":true,"result":{"message_id":88,"date":1,"chat":{"id":42,"type":"private"}}}`)
	})}
	b, err := bot.New("1234:fake-secret", bot.WithSkipGetMe(), bot.WithHTTPClient(time.Second, client),
		bot.WithNotAsyncHandlers(), bot.WithDefaultHandler(func(context.Context, *bot.Bot, *models.Update) {}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	q := newQueues(ctx)
	h := &handlers{logger: slog.Default(), users: &testUsers{}}
	h.register(b, q)
	process := func(input string) {
		var u models.Update
		if err := json.Unmarshal([]byte(input), &u); err != nil {
			t.Fatal(err)
		}
		b.ProcessUpdate(ctx, &u)
	}
	process(`{"message":{"chat":{"id":42,"type":"private"},"text":"/start test"}}`)
	process(`{"callback_query":{"id":"a","from":{"id":42},"message":{"chat":{"id":42,"type":"private"},"message_id":88,"date":1},"data":"lang:ru"}}`)
	process(`{"message":{"chat":{"id":42,"type":"private"},"text":"/help"}}`)
	process(`{"message":{"chat":{"id":43,"type":"private"},"text":"/help"}}`)
	process(`{"callback_query":{"id":"b","from":{"id":42},"message":{"chat":{"id":42,"type":"private"},"message_id":89,"date":1},"data":"menu"}}`)
	process(`{"callback_query":{"id":"c","from":{"id":42},"message":{"chat":{"id":42,"type":"private"},"message_id":89,"date":1},"data":"lang:en"}}`)
	process(`{"callback_query":{"id":"d","from":{"id":42},"message":{"chat":{"id":42,"type":"private"},"message_id":89,"date":1},"data":"help"}}`)
	process(`{"message":{"chat":{"id":-3,"type":"group"},"text":"/start"}}`)
	process(`{"message":{"chat":{"id":42,"type":"private"},"text":"/starter"}}`)
	process(`{"message":{"chat":{"id":42,"type":"private"},"text":"hello"}}`)
	process(`{"callback_query":{"id":"e","from":{"id":42},"data":"lang:ru"}}`)
	process(`{"callback_query":{"id":"f","from":{"id":42},"message":{"chat":{"id":43,"type":"private"},"message_id":8,"date":1},"data":"lang:ru"}}`)
	process(`{"callback_query":{"id":"g","from":{"id":42},"message":{"chat":{"id":42,"type":"private"},"message_id":8,"date":1},"data":"unknown"}}`)
	q.close()
	close(got)
	// Chat 43 may finish at any point in chat 42's sequence.
	var actions []string
	var other int
	for c := range got {
		if c.method == "answerCallbackQuery" {
			actions = append(actions, "ack "+c.callback)
			continue
		}
		var markup models.InlineKeyboardMarkup
		if err := json.Unmarshal([]byte(c.markup), &markup); err != nil || len(markup.InlineKeyboard) == 0 || len(markup.InlineKeyboard[0]) == 0 {
			t.Fatalf("invalid keyboard %q", c.markup)
		}
		first := markup.InlineKeyboard[0][0]
		if first.URL != "" && first.URL != "https://github.com/gilevski-tla-dev/ton-ledger" {
			t.Errorf("incorrect source URL %q", first.URL)
		}
		if c.chat == "43" {
			other++
			if c.method != "sendMessage" || first.Text != "💻 Source code" || first.URL == "" {
				t.Error("language leaked between chats")
			}
			continue
		}
		if c.chat != "42" || c.text == "" {
			t.Errorf("unexpected reply %+v", c)
		}
		if strings.Contains(c.text, "/help") && first.URL == "" {
			t.Error("missing source URL")
		}
		actions = append(actions, strings.Join(strings.Fields(c.method+" "+c.message+" "+first.Text+" "+first.CallbackData), " "))
	}
	want := []string{
		"sendMessage Русский lang:ru",
		"ack a", "editMessageText 88 English lang:en",
		"sendMessage 💻 Исходный код",
		"ack b", "editMessageText 89 English lang:en",
		"ack c", "editMessageText 89 Русский lang:ru",
		"ack d", "editMessageText 89 💻 Source code",
		"ack e", "ack f", "ack g",
	}
	if other != 1 || strings.Join(actions, "|") != strings.Join(want, "|") {
		t.Fatalf("unexpected conversation %v, other chat replies %d", actions, other)
	}
}

func TestPollingStopsOnSetupError(t *testing.T) {
	for _, code := range []int{401, 404, 409} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			var logs bytes.Buffer
			client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				_, _ = io.Copy(io.Discard, req.Body)
				return response(code, fmt.Sprintf(`{"ok":false,"error_code":%d,"description":"fake-secret"}`, code))
			})}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			err := run(ctx, "1234:fake-secret", slog.New(slog.NewTextHandler(&logs, nil)), client, &testUsers{}, 10, nil)
			if err == nil || strings.Contains(err.Error()+logs.String(), "fake-secret") {
				t.Fatal("expected a safe setup error")
			}
		})
	}
}

func TestDelivery(t *testing.T) {
	var logs bytes.Buffer
	h := &handlers{logger: slog.New(slog.NewTextHandler(&logs, nil))}
	calls := 0
	h.deliver(t.Context(), "sendMessage", func() error {
		calls++
		return errors.New("https://api.telegram.org/bot1234:fake-secret/sendMessage")
	})
	if calls != 1 || logs.Len() == 0 || strings.Contains(logs.String(), "fake-secret") {
		t.Fatal("transport errors must be logged safely and never retried")
	}
	calls = 0
	h.deliver(t.Context(), "sendMessage", func() error {
		calls++
		if calls == 1 {
			return &bot.TooManyRequestsError{RetryAfter: 1}
		}
		return nil
	})
	if calls != 2 {
		t.Fatal("expected one retry")
	}
}

func TestPollingDispatchAndShutdown(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	sent := make(chan struct{}, 1)
	var polls int
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		switch path.Base(r.URL.Path) {
		case "getUpdates":
			polls++
			if polls == 1 {
				if r.FormValue("allowed_updates") != `["message","callback_query"]` {
					t.Error("unexpected allowed updates")
				}
				return response(200, `{"ok":true,"result":[{"update_id":100,"message":{"chat":{"id":42,"type":"private"},"text":"/start"}}]}`)
			}
			if r.FormValue("offset") != "101" {
				t.Error("update not confirmed")
			}
			select {
			case <-sent:
				cancel()
			case <-r.Context().Done():
			}
			return nil, context.Canceled
		case "sendMessage":
			if r.FormValue("chat_id") != "42" || !strings.Contains(r.FormValue("text"), "Welcome") {
				t.Error("unexpected reply")
			}
			sent <- struct{}{}
			return response(200, `{"ok":true,"result":{"message_id":88,"date":1,"chat":{"id":42,"type":"private"}}}`)
		default:
			t.Error("unexpected Telegram request")
			return nil, errors.New("unexpected request")
		}
	})}
	err := run(ctx, "1234:fake-secret", slog.Default(), client, &testUsers{}, 10, nil)
	if err != nil || ctx.Err() != context.Canceled || polls != 2 {
		t.Fatalf("polls=%d, ctx=%v, error=%v", polls, ctx.Err(), err)
	}
}

type unavailableStore struct{ wallet.Store }

func (unavailableStore) Language(context.Context, int64) (i18n.Language, error) {
	return "", errors.New("private-value")
}

func (unavailableStore) SetLanguage(context.Context, int64, i18n.Language) error {
	return errors.New("private-value")
}

func TestStorageFailureDoesNotConfirmLanguageChange(t *testing.T) {
	var logs bytes.Buffer
	calls := 0
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		calls++
		if path.Base(r.URL.Path) != "sendMessage" || r.FormValue("text") != i18n.Unavailable || r.FormValue("reply_markup") != "" {
			t.Error("expected a bilingual warning without replacing the menu")
		}
		return response(200, `{"ok":true,"result":{"message_id":88,"date":1,"chat":{"id":42,"type":"private"}}}`)
	})}
	b, err := bot.New("1234:fake-secret", bot.WithSkipGetMe(), bot.WithHTTPClient(time.Second, client))
	if err != nil {
		t.Fatal(err)
	}
	h := handlers{logger: slog.New(slog.NewTextHandler(&logs, nil)), users: unavailableStore{}}
	h.show(t.Context(), b, 42, 88, "lang:ru")
	h.show(t.Context(), b, 42, 0, "help")
	if calls != 2 || strings.Contains(logs.String(), "private-value") {
		t.Fatal("expected safe handling of read and write failures")
	}
}
