package telegram

import (
	"context"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type testWallets struct {
	testUsers
	item                   wallet.Wallet
	adds, renames, removes int
}

func (s *testWallets) AddWallet(_ context.Context, user int64, input string, limit int) (wallet.Wallet, error) {
	s.adds++
	if user != 42 || limit != 1 {
		return wallet.Wallet{}, wallet.ErrLimit
	}
	addr, err := wallet.Normalize(input)
	if err != nil {
		return wallet.Wallet{}, err
	}
	if s.item.Address == addr {
		return wallet.Wallet{}, wallet.ErrDuplicate
	}
	s.item = wallet.Wallet{ID: 7, Address: addr}
	return s.item, nil
}

func (s *testWallets) ListWallets(_ context.Context, user int64) ([]wallet.Wallet, error) {
	if user == 42 && s.item.ID != 0 {
		return []wallet.Wallet{s.item}, nil
	}
	return nil, nil
}

func (s *testWallets) GetWallet(_ context.Context, user, id int64) (wallet.Wallet, error) {
	if user != 42 || s.item.ID != id {
		return wallet.Wallet{}, wallet.ErrNotFound
	}
	return s.item, nil
}

func (s *testWallets) RenameWallet(ctx context.Context, user, id int64, input string) error {
	if _, err := s.GetWallet(ctx, user, id); err != nil {
		return err
	}
	name, err := wallet.Label(input)
	if err != nil {
		return err
	}
	s.renames++
	s.item.Label = name
	return nil
}

func (s *testWallets) RemoveWallet(ctx context.Context, user, id int64) error {
	if _, err := s.GetWallet(ctx, user, id); err != nil {
		return err
	}
	s.removes++
	s.item = wallet.Wallet{}
	return nil
}

type balanceFunc func(context.Context, string) (wallet.NanoTON, error)

func (f balanceFunc) Balance(ctx context.Context, address string) (wallet.NanoTON, error) {
	return f(ctx, address)
}

func TestWalletConversation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var replies []string
	var keyboards []string
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		if path.Base(r.URL.Path) == "answerCallbackQuery" {
			return response(200, `{"ok":true,"result":true}`)
		}
		if r.FormValue("chat_id") != "42" {
			t.Error("wrong recipient")
		}
		replies = append(replies, r.FormValue("text"))
		keyboards = append(keyboards, r.FormValue("reply_markup"))
		return response(200, `{"ok":true,"result":{"message_id":88,"date":1,"chat":{"id":42,"type":"private"}}}`)
	})}
	b, err := bot.New("1234:fake-secret", bot.WithSkipGetMe(), bot.WithHTTPClient(time.Second, client), bot.WithNotAsyncHandlers())
	if err != nil {
		t.Fatal(err)
	}
	users := &testWallets{}
	users.langs.Store(int64(42), i18n.Russian)
	raw := "0:" + strings.Repeat("0", 64)
	lookups := 0
	provider := balanceFunc(func(ctx context.Context, address string) (wallet.NanoTON, error) {
		if address != raw {
			t.Error("wrong balance address")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("missing balance timeout")
		}
		lookups++
		return wallet.NanoTON(lookups) * 1_000_000_001, nil
	})
	h := handlers{logger: slog.Default(), users: users, limit: 1, balances: provider}
	q := newQueues(ctx)
	h.register(b, q)
	chat := models.Chat{ID: 42, Type: models.ChatTypePrivate}
	send := func(text string) {
		b.ProcessUpdate(ctx, &models.Update{Message: &models.Message{Chat: chat, Text: text}})
	}
	tap := func(data string) {
		cb := &models.CallbackQuery{ID: "tap", From: models.User{ID: 42}, Data: data}
		cb.Message.Message = &models.Message{ID: 88, Chat: chat}
		b.ProcessUpdate(ctx, &models.Update{CallbackQuery: cb})
	}
	const friendly = "UQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAJKZ"
	send("/wallets")
	tap("add")
	send("/cancel")
	send(raw)
	tap("add")
	send("invalid private input")
	send(raw)
	tap("add")
	send(friendly)
	tap("rename:7")
	send("Биржа")
	tap("wallets")
	tap("view:7")
	tap("remove:7")
	tap("view:7")
	tap("balance:7")
	tap("balance:7")
	tap("remove:7")
	tap("confirm:7")
	tap("confirm:7")
	tap("balance:7")
	tap("wallets")
	q.close()
	tr := i18n.For(i18n.Russian)
	named := "Биржа\n" + friendly
	confirm := tr.AskRemove + "\n\n" + named
	want := []string{tr.Empty, tr.AskAddress, tr.Empty, tr.AskAddress, tr.InvalidAddress, friendly,
		tr.AskAddress, tr.Duplicate, tr.AskLabel + "\n\n" + friendly, named, "1/1", named, confirm,
		named, named + "\n\nБаланс · 1.000000001 TON", "Баланс · 2.000000002 TON",
		confirm, tr.Removed, tr.Missing, tr.Missing, tr.Empty}
	if len(replies) != len(want) {
		t.Fatalf("unexpected replies: %v", replies)
	}
	for i, part := range want {
		if !strings.Contains(replies[i], part) || strings.Contains(replies[i], "private input") || strings.Contains(replies[i], raw) {
			t.Errorf("reply %d: %q, want %q", i, replies[i], part)
		}
	}
	if !strings.Contains(keyboards[10], "Биржа · UQAAAAAA…AAAJKZ") {
		t.Error("expected abbreviated user-friendly address in wallet list")
	}
	if !strings.Contains(keyboards[10], "view:7") || strings.Contains(keyboards[10], `"add"`) || !strings.Contains(keyboards[12], "confirm:7") {
		t.Error("invalid wallet actions")
	}
	if lookups != 2 || !strings.Contains(keyboards[11], "balance:7") || !strings.Contains(keyboards[14], tr.RefreshBalance) || !strings.Contains(replies[14], "UTC") {
		t.Error("unexpected balance requests or actions")
	}
	if users.adds != 3 || users.renames != 1 || users.removes != 1 {
		t.Errorf("writes: %d %d %d", users.adds, users.renames, users.removes)
	}
}

func TestWalletPages(t *testing.T) {
	items := make([]wallet.Wallet, 9)
	for i := range items {
		items[i] = wallet.Wallet{ID: int64(i + 1), Address: "0:" + strings.Repeat("1", 64)}
	}
	tr := i18n.For(i18n.English)
	first := list(tr, items, 0, 10).keyboard.InlineKeyboard
	last := list(tr, items, 999, 10).keyboard.InlineKeyboard
	if first[8][0].CallbackData != "page:1" || last[0][0].CallbackData != "view:9" || last[1][0].CallbackData != "page:0" {
		t.Error("missing wallet or page navigation")
	}
}

func TestBalanceVisibility(t *testing.T) {
	item := wallet.Wallet{ID: 7, Address: "0:" + strings.Repeat("1", 64), Label: "Wallet"}
	users := &testWallets{item: item}
	tr := i18n.For(i18n.English)
	for _, tc := range []struct {
		user int64
		err  error
		want string
	}{
		{43, nil, tr.Missing},
		{42, nil, "Balance · 0 TON"},
		{42, wallet.ErrRateLimited, tr.BalanceLimited},
		{42, wallet.ErrNoBalanceData, tr.BalanceMissing},
		{42, context.DeadlineExceeded, tr.BalanceUnavailable},
	} {
		calls := 0
		h := handlers{users: users, balances: balanceFunc(func(context.Context, string) (wallet.NanoTON, error) {
			calls++
			return 0, tc.err
		})}
		page, err := h.render(t.Context(), tc.user, "balance:7", nil, "")
		if err != nil || !strings.Contains(page.text, tc.want) {
			t.Fatalf("expected %q, got %q (%v)", tc.want, page.text, err)
		}
		if tc.user != 42 {
			if calls != 0 || strings.Contains(page.text, item.DisplayAddress()) {
				t.Error("foreign subscription exposed")
			}
			continue
		}
		if calls != 1 || page.keyboard.InlineKeyboard[0][0].CallbackData != "balance:7" {
			t.Error("expected a refresh button")
		}
		if tc.err != nil && strings.Contains(page.text, "0 TON") {
			t.Error("error presented as zero balance")
		}
	}
}
