package telegram

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type testWallets struct {
	testUsers
	item                   wallet.Wallet
	adds, renames, removes int
}

func (s *testWallets) InsertWallet(_ context.Context, user int64, network wallet.Network, addr string, checkCount func(int64) error) (wallet.Wallet, error) {
	s.adds++
	if user != 42 {
		return wallet.Wallet{}, wallet.ErrNotFound
	}
	if s.item.Network == network && s.item.Address == addr {
		return wallet.Wallet{}, wallet.ErrDuplicate
	}
	if err := checkCount(1); err != nil {
		return wallet.Wallet{}, err
	}
	s.item = wallet.Wallet{ID: 7, Network: network, Address: addr}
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
	s.renames++
	s.item.Label = input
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

type balanceFunc func(context.Context, string) (ton.NanoTON, error)

func (f balanceFunc) Balance(ctx context.Context, address string) (ton.NanoTON, error) {
	return f(ctx, address)
}

func (f balanceFunc) Jettons(context.Context, string, int, int) (ton.JettonPage, error) {
	return ton.JettonPage{USDT: "5.25"}, nil
}

func (f balanceFunc) USDT(context.Context, string) (string, error) {
	return "", nil
}

func walletHandlers(users *testWallets, provider ton.Backend) *handlers {
	registry, err := blockchain.NewRegistry(blockchain.Entry{Provider: ton.New(provider)})
	if err != nil {
		panic(err)
	}
	wallets := service.NewWalletService(users, 1, registry)
	return &handlers{logger: slog.Default(), users: users, wallets: wallets, balances: service.NewBalanceService(wallets)}
}

func TestWalletConversation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var replies []string
	var keyboards []string
	var modes []string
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
		modes = append(modes, r.FormValue("parse_mode"))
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
	provider := balanceFunc(func(ctx context.Context, address string) (ton.NanoTON, error) {
		if address != raw {
			t.Error("wrong balance address")
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("missing balance timeout")
		}
		lookups++
		return ton.NanoTON(lookups) * 1_000_000_001, nil
	})
	h := walletHandlers(users, provider)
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
	tap("network:ton:mainnet")
	send("/cancel")
	send(raw)
	tap("add")
	tap("network:ton:mainnet")
	send("invalid private input")
	send(raw)
	tap("add")
	tap("network:ton:mainnet")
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
	named := "💎 <b>Биржа</b> · TON\n<code>" + friendly + "</code>"
	confirm := tr.AskRemove + "\n\nБиржа · TON\n" + friendly
	want := []string{tr.Empty, tr.ChooseNetwork, tr.AskAddress, tr.Empty, tr.ChooseNetwork, tr.AskAddress, tr.InvalidAddress, friendly,
		tr.ChooseNetwork, tr.AskAddress, tr.Duplicate, tr.AskLabel + "\n\n" + friendly, named, "1/1", named, confirm,
		named, named + "\n\n💵 <b>" + tr.NoValue + "</b>\n\n💰 <b>Баланс</b>\n5.000000005 TON", "💰 <b>Баланс</b>\n6.000000006 TON",
		confirm, tr.Removed, tr.Missing, tr.Missing, tr.Empty}
	if len(replies) != len(want) {
		t.Fatalf("unexpected replies: %v", replies)
	}
	for i, part := range want {
		if !strings.Contains(replies[i], part) || strings.Contains(replies[i], "private input") || strings.Contains(replies[i], raw) {
			t.Errorf("reply %d: %q, want %q", i, replies[i], part)
		}
	}
	if !strings.Contains(keyboards[13], "Биржа · UQAAAAAA…AAAJKZ") {
		t.Error("expected abbreviated user-friendly address in wallet list")
	}
	if !strings.Contains(keyboards[13], "view:7") || strings.Contains(keyboards[13], `"add"`) || !strings.Contains(keyboards[15], "confirm:7") {
		t.Error("invalid wallet actions")
	}
	// Adding, renaming, opening and returning from delete confirmation all show balances.
	for _, i := range []int{7, 12, 14, 16, 17, 18} {
		if modes[i] != "HTML" || !strings.Contains(replies[i], "💰 <b>Баланс</b>") || !strings.Contains(replies[i], "5.25 USDT") || !strings.Contains(keyboards[i], tr.RefreshBalance) || strings.Contains(keyboards[i], "Показать баланс") {
			t.Errorf("missing automatic balances at %d: %s", i, replies[i])
		}
	}
	var markup models.InlineKeyboardMarkup
	if err := json.Unmarshal([]byte(keyboards[7]), &markup); err != nil {
		t.Fatal(err)
	}
	rows := markup.InlineKeyboard
	if len(rows) != 3 || len(rows[0]) != 2 || len(rows[1]) != 2 || len(rows[2]) != 1 {
		t.Fatalf("expected 2/2/1 keyboard: %v", rows)
	}
	for _, expected := range []struct {
		row, col      int
		title, action string
	}{
		{0, 0, "🔄 Обновить", "balance:7"}, {0, 1, "🪙 Токены", "tokens:7:0"},
		{1, 0, "✏️ Название", "rename:7"}, {1, 1, "🗑 Удалить", "remove:7"},
		{2, 0, "⬅️ Мои кошельки", "wallets"},
	} {
		b := rows[expected.row][expected.col]
		if b.Text != expected.title || b.CallbackData != expected.action {
			t.Errorf("wrong button %v", b)
		}
	}
	if lookups != 6 || !strings.Contains(keyboards[14], "balance:7") || !strings.Contains(keyboards[17], tr.RefreshBalance) || !strings.Contains(replies[17], "UTC") {
		t.Error("unexpected balance requests or actions")
	}
	if users.adds != 2 || users.renames != 1 || users.removes != 1 {
		t.Errorf("writes: %d %d %d", users.adds, users.renames, users.removes)
	}
}

func TestWalletPages(t *testing.T) {
	items := make([]wallet.Wallet, 9)
	for i := range items {
		items[i] = wallet.Wallet{Network: ton.Mainnet, ID: int64(i + 1), Address: "0:" + strings.Repeat("1", 64)}
	}
	tr := i18n.For(i18n.English)
	wallets := service.WalletList{Items: items, Limit: 10}
	first := list(tr, wallets, 0).keyboard.InlineKeyboard
	last := list(tr, wallets, 999).keyboard.InlineKeyboard
	if first[8][0].CallbackData != "page:1" || last[0][0].CallbackData != "view:9" || last[1][0].CallbackData != "page:0" {
		t.Error("missing wallet or page navigation")
	}
}

func TestBalanceVisibility(t *testing.T) {
	item := wallet.Wallet{Network: ton.Mainnet, ID: 7, Address: "0:" + strings.Repeat("1", 64), Label: "Wallet"}
	users := &testWallets{item: item}
	tr := i18n.For(i18n.English)
	for _, tc := range []struct {
		user int64
		err  error
		want string
	}{
		{43, nil, tr.Missing},
		{42, nil, "💰 <b>Balance</b>\n0 TON"},
		{42, wallet.ErrRateLimited, tr.BalanceLimited},
		{42, wallet.ErrNoBalanceData, tr.BalanceMissing},
		{42, context.DeadlineExceeded, tr.BalanceUnavailable},
	} {
		calls := 0
		h := walletHandlers(users, balanceFunc(func(context.Context, string) (ton.NanoTON, error) {
			calls++
			return 0, tc.err
		}))
		page, err := h.render(t.Context(), tc.user, "balance:7", nil, "")
		if err != nil || !strings.Contains(page.text, tc.want) {
			t.Fatalf("expected %q, got %q (%v)", tc.want, page.text, err)
		}
		if tc.user != 42 {
			if calls != 0 || strings.Contains(page.text, ton.DisplayAddress(item.Address)) {
				t.Error("foreign subscription exposed")
			}
			continue
		}
		if calls != 1 || page.keyboard.InlineKeyboard[0][0].CallbackData != "balance:7" {
			t.Error("expected a refresh button")
		}
		if tc.err != nil && (strings.Contains(page.text, "0 TON") || !strings.Contains(page.text, "5.25 USDT")) {
			t.Error("error presented as zero balance")
		}
	}
}

type tokenProvider struct {
	balanceFunc
	pages []int
}

func (p *tokenProvider) Jettons(_ context.Context, _ string, page, size int) (ton.JettonPage, error) {
	if size == 100 && page > 0 {
		return ton.JettonPage{}, nil
	}
	p.pages = append(p.pages, page)
	if page == 2 {
		return ton.JettonPage{}, context.DeadlineExceeded
	}
	return ton.JettonPage{Tokens: []wallet.Asset{{Symbol: "PI", Amount: "1.53", Contract: "0:" + strings.Repeat("3", 64)}}, More: true}, nil
}

func TestTokenNavigationAndIsolation(t *testing.T) {
	users := &testWallets{item: wallet.Wallet{Network: ton.Mainnet, ID: 7, Address: "0:" + strings.Repeat("1", 64)}}
	provider := &tokenProvider{balanceFunc: func(context.Context, string) (ton.NanoTON, error) { return 1_000_000_000, nil }}
	h := walletHandlers(users, provider)
	tr := i18n.For(i18n.English)
	for _, tc := range []struct {
		user                 int64
		action, want, button string
	}{
		{43, "tokens:7:1", tr.Missing, "wallets"},
		{42, "tokens:8:1", tr.Missing, "wallets"},
		{42, "view:7", "💰 <b>Balance</b>\n1 TON", "tokens:7:0"},
		{42, "jettons:7:0", "1.53 PI", "tokens:7:1"},
		{42, "tokens:7:1", "1.53 PI", "tokens:7:2"},
		{42, "tokens:7:2", tr.TokenError, "tokens:7:1"},
	} {
		if !walletAction.MatchString(tc.action) {
			t.Fatalf("unroutable callback %q", tc.action)
		}
		page, err := h.render(t.Context(), tc.user, tc.action, nil, "")
		if err != nil || !strings.Contains(page.text, tc.want) {
			t.Fatalf("%s: %q, %v", tc.action, page.text, err)
		}
		found := false
		for _, row := range page.keyboard.InlineKeyboard {
			for _, b := range row {
				if b.CallbackData == tc.button {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("missing %s", tc.button)
		}
	}
	if len(provider.pages) != 4 || provider.pages[0] != 0 || provider.pages[1] != 0 || provider.pages[2] != 1 || provider.pages[3] != 2 {
		t.Errorf("unexpected requests: %v", provider.pages)
	}
}

func TestTokenPreviewAndEscaping(t *testing.T) {
	tr := i18n.For(i18n.Russian)
	item := wallet.Wallet{Address: "0:" + strings.Repeat("0", 64), Label: "A <b> & B"}
	if name := walletHeader(tr, item); !strings.Contains(name, "A &lt;b&gt; &amp; B") {
		t.Fatal("unescaped wallet name")
	}
	portfolio := wallet.TokenPage{Pinned: wallet.Asset{Contract: ton.USDTMaster, Amount: "90.05", Symbol: "USDT"}}
	for _, symbol := range []string{"NOT", "DOGS", "PI", "FOUR"} {
		portfolio.Items = append(portfolio.Items, wallet.Asset{Amount: "3", Symbol: symbol, Contract: item.Address, DisplayContract: ton.DisplayContract(item.Address)})
	}
	summary := portfolio
	summary.Items, summary.More = portfolio.Items[:3], true
	preview := tokenText(tr, summary, nil, true, service.Valuation{})
	if !strings.Contains(preview, "90.05 USDT") || !strings.Contains(preview, "3 NOT\n3 DOGS\n3 PI") || strings.Contains(preview, "FOUR") || !strings.Contains(preview, tr.MoreTokens) {
		t.Fatalf("bad preview %q", preview)
	}
	full := tokenText(tr, portfolio, nil, false, service.Valuation{})
	const master = "<code>EQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM9c</code>"
	if !strings.Contains(full, "3 FOUR\n"+master) || strings.Contains(full, item.Address) {
		t.Fatalf("incomplete token page %q", full)
	}
	portfolio.Items[0].Symbol = ""
	preview = tokenText(tr, summary, nil, true, service.Valuation{})
	if !strings.Contains(preview, "3 Токен\n"+master) || strings.Contains(preview, item.Address) {
		t.Fatalf("unexpected unnamed token preview %q", preview)
	}
}

func TestTONSurvivesJettonFailure(t *testing.T) {
	tr := i18n.For(i18n.English)
	page := balancePage(tr, service.Overview{
		Wallet: wallet.Wallet{Network: ton.Mainnet, ID: 1, Address: "0:" + strings.Repeat("0", 64)},
		Native: wallet.Balance{Amount: "1.23", Symbol: "TON"}, TokenErr: context.DeadlineExceeded,
	})
	if !strings.Contains(page.text, "1.23 TON") || !strings.Contains(page.text, tr.TokenError) || strings.Contains(page.text, tr.NoTokens) {
		t.Fatalf("partial result: %s", page.text)
	}
}

func TestUSDDisplay(t *testing.T) {
	result := service.Overview{
		Wallet: wallet.Wallet{Network: ton.Mainnet, ID: 1, Address: "0:" + strings.Repeat("1", 64)},
		Native: wallet.Balance{Amount: "2", Symbol: "TON"},
		Tokens: wallet.TokenPage{Pinned: wallet.Asset{Symbol: "USDT", Amount: "10", Contract: ton.USDTMaster}, Items: []wallet.Asset{{Contract: "other", Amount: "4", Symbol: "ABC"}}},
		USD: service.Valuation{Total: "1234.56", Partial: true, Unpriced: 1, OldestStale: time.Date(2026, 1, 1, 12, 30, 0, 0, time.UTC),
			Values: map[string]string{wallet.Native: "6.50", ton.USDTMaster: "9.99", "other": "1218.07"}},
	}
	tr := i18n.For(i18n.Russian)
	card := balancePage(tr, result).text
	for _, part := range []string{"Частичная оценка ≈ $1 234,56", "2 TON ≈ $6,50", "10 USDT ≈ $9,99", "4 ABC ≈ $1 218,07", "Без оценки · 1", "12:30:00 UTC"} {
		if !strings.Contains(card, part) {
			t.Fatalf("missing %q in %s", part, card)
		}
	}
	en := i18n.For(i18n.English)
	result.USD.Partial = false
	result.USD.Unpriced = 0
	result.USD.OldestStale = time.Time{}
	if !strings.Contains(balancePage(en, result).text, "Wallet value ≈ $1,234.56") {
		t.Fatal("missing full total")
	}
	page := tokensPage(en, service.TokenPage{Wallet: result.Wallet, Tokens: result.Tokens, USD: result.USD})
	if !strings.Contains(page.text, "4 ABC ≈ $1,218.07") || strings.Contains(page.text, "Wallet value") {
		t.Fatal(page.text)
	}
}
