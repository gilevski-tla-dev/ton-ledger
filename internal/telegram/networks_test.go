package telegram

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/cache"
	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// Both test chains have the same canonical address and contract, with
// independent native units, display formats and market prices.
type exampleChain struct {
	id                                  wallet.Network
	symbol, rate                        string
	nativeCalls, tokenCalls, priceCalls int
}

func (p *exampleChain) Info() blockchain.Info {
	return blockchain.Info{ID: p.id, Name: p.symbol, Source: p.symbol + " explorer"}
}

func (p *exampleChain) NormalizeAddress(s string) (string, error) {
	if s != p.symbol+"-account" {
		return "", wallet.ErrAddress
	}
	return "account", nil
}

func (p *exampleChain) DisplayAddress(s string) string { return p.symbol + "-" + s }

func (p *exampleChain) NativeBalance(_ context.Context, address string) (wallet.Balance, error) {
	p.nativeCalls++
	if address != "account" {
		return wallet.Balance{}, wallet.ErrAddress
	}
	return wallet.Balance{Symbol: p.symbol, Amount: "12.5"}, nil
}

func (p *exampleChain) Tokens(_ context.Context, address string, page, size int) (wallet.TokenPage, error) {
	p.tokenCalls++
	if address != "account" || page != 0 {
		return wallet.TokenPage{}, wallet.ErrAddress
	}
	return wallet.TokenPage{Items: []wallet.Asset{{Contract: "shared", Symbol: "TKN", Amount: "2.5"}}}, nil
}

func (p *exampleChain) GetPrices(_ context.Context, assets []string) (map[string]wallet.Quote, error) {
	p.priceCalls++
	quotes := map[string]wallet.Quote{}
	for _, key := range assets {
		if key == wallet.Native || key == "shared" {
			quotes[key] = wallet.Quote{PriceUSD: p.rate}
		}
	}
	return quotes, nil
}

func TestNetworkSelectionAndSharedCache(t *testing.T) {
	chains := []*exampleChain{
		{id: wallet.Network{Chain: "alpha", Environment: "mainnet"}, symbol: "AAA", rate: "2"},
		{id: wallet.Network{Chain: "beta", Environment: "mainnet"}, symbol: "BBB", rate: "3"},
		{id: wallet.Network{Chain: "beta", Environment: "testnet"}, symbol: "BBB", rate: "4"},
	}
	shared := cache.NewFallback(nil)
	var entries []blockchain.Entry
	for _, c := range chains {
		entries = append(entries, blockchain.Entry{Provider: c, Prices: service.NewPriceService(c.id, c, shared, time.Minute, 5*time.Minute)})
	}
	registry, err := blockchain.NewRegistry(entries...)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range chains {
		users := &testWallets{}
		wallets := service.NewWalletService(users, 1, registry)
		h := handlers{users: users, wallets: wallets, balances: service.NewBalanceService(wallets)}
		render := func(action string, p *prompt, input string) screen {
			t.Helper()
			page, err := h.render(t.Context(), 42, action, p, input)
			if err != nil {
				t.Fatal(err)
			}
			return page
		}
		menu := render("add", nil, "")
		choice := menu.keyboard.InlineKeyboard[i][0]
		if choice.CallbackData != "network:"+c.id.String() || !walletAction.MatchString(choice.CallbackData) {
			t.Fatal(choice)
		}
		ask := render(choice.CallbackData, nil, "")
		if ask.prompt == nil || !strings.Contains(ask.text, c.Info().Source) {
			t.Fatal(ask.text)
		}
		retry := render("", ask.prompt, "bad")
		if retry.prompt == nil || retry.prompt.network != c.id || users.adds != 0 {
			t.Fatal("lost selected network after retry")
		}
		card := render("", retry.prompt, c.symbol+"-account")
		if users.item.Address != "account" || users.item.Network != c.id {
			t.Fatal(users.item)
		}
		total := []string{"$30.00", "$45.00", "$60.00"}[i]
		for _, view := range []screen{card, render("balance:7", nil, "")} {
			for _, want := range []string{total, "12.5 " + c.symbol, c.symbol + "-account", "2.5 TKN"} {
				if !strings.Contains(view.text, want) {
					t.Fatalf("missing %s in %s", want, view.text)
				}
			}
			if c.id.Environment == "testnet" && !strings.Contains(view.text, "testnet") {
				t.Fatal(view.text)
			}
		}
		tokens := render("tokens:7:0", nil, "")
		if !strings.Contains(tokens.text, "<code>shared</code>") {
			t.Fatal(tokens.text)
		}
		if _, err := h.render(t.Context(), 43, "view:7", nil, ""); err != nil {
			t.Fatal(err)
		}
		if c.nativeCalls != 2 || c.tokenCalls != 3 || c.priceCalls != 1 {
			t.Fatalf("unexpected requests: %+v", c)
		}
	}
}

func TestDisabledNetwork(t *testing.T) {
	active := &exampleChain{id: wallet.Network{Chain: "active", Environment: "mainnet"}, symbol: "A"}
	registry, err := blockchain.NewRegistry(blockchain.Entry{Provider: active})
	if err != nil {
		t.Fatal(err)
	}
	old := wallet.Network{Chain: "old", Environment: "mainnet"}
	users := &testWallets{item: wallet.Wallet{ID: 7, Network: old, Address: "account"}}
	wallets := service.NewWalletService(users, 2, registry)
	h := handlers{users: users, wallets: wallets, balances: service.NewBalanceService(wallets)}
	if _, err := wallets.Add(t.Context(), 42, old, "A-account"); err != wallet.ErrNetwork || users.adds != 0 {
		t.Fatal(err)
	}
	for _, action := range []string{"network:old:mainnet", "view:7", "tokens:7:0"} {
		page, err := h.render(t.Context(), 42, action, nil, "")
		if err != nil || page.prompt != nil || page.text != i18n.For(i18n.English).NetworkUnavailable {
			t.Fatalf("%s: %s %v", action, page.text, err)
		}
	}
	if active.nativeCalls+active.tokenCalls != 0 {
		t.Fatal("routed to wrong provider")
	}
	if _, err := h.render(t.Context(), 42, "confirm:7", nil, ""); err != nil || users.removes != 1 {
		t.Fatal("cannot remove disabled network")
	}
}
