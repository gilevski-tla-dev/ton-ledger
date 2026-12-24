package service

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type testProvider struct {
	tokens                   wallet.JettonPage
	tonErr, tokenErr, usdErr error
	addresses                []string
	pages                    []int
	usdCalls                 int
}

func (p *testProvider) Balance(_ context.Context, address string) (wallet.NanoTON, error) {
	p.addresses = append(p.addresses, address)
	return 123, p.tonErr
}

func (p *testProvider) Jettons(_ context.Context, address string, page, size int) (wallet.JettonPage, error) {
	p.addresses = append(p.addresses, address)
	p.pages = append(p.pages, page)
	if size == 100 && page > 0 {
		return wallet.JettonPage{}, context.DeadlineExceeded
	}
	return p.tokens, p.tokenErr
}

func (p *testProvider) USDT(_ context.Context, address string) (string, error) {
	p.addresses = append(p.addresses, address)
	p.usdCalls++
	if p.usdErr != nil {
		return "", p.usdErr
	}
	return "5.25", nil
}

func TestSubscriptionRequired(t *testing.T) {
	ctx := t.Context()
	provider := &testProvider{}
	repo := &testRepo{}
	s := NewBalanceService(NewWalletService(repo, 1), provider, nil)
	if _, err := s.AddAndOverview(ctx, 42, "invalid"); err != wallet.ErrAddress {
		t.Fatalf("invalid input: %v", err)
	}
	repo.item = wallet.Wallet{ID: 7, Address: friendly}
	if _, err := s.Overview(ctx, 43, 7); err != wallet.ErrNotFound {
		t.Fatalf("foreign subscription: %v", err)
	}
	if _, err := s.Tokens(ctx, 42, 8, 0); err != wallet.ErrNotFound {
		t.Fatalf("missing subscription: %v", err)
	}
	if _, err := s.Tokens(ctx, 42, 7, -1); err != wallet.ErrNotFound {
		t.Fatalf("invalid page: %v", err)
	}
	if len(provider.addresses) != 0 {
		t.Fatal("provider contacted without an authorized request")
	}
}

func TestOverviewAndTokenPages(t *testing.T) {
	ctx := t.Context()
	repo := &testRepo{}
	p := &testProvider{tokens: wallet.JettonPage{
		More:   true,
		Tokens: []wallet.Jetton{{Scam: true}, {Invalid: true}, {NSFW: true}, {Symbol: "A"}, {Symbol: "B"}, {Symbol: "C"}, {Symbol: "D"}},
	}}
	for i := range p.tokens.Tokens {
		p.tokens.Tokens[i].Master = fmt.Sprintf("0:%064x", i+1)
	}
	s := NewBalanceService(NewWalletService(repo, 1), p, nil)
	out, err := s.AddAndOverview(ctx, 42, friendly)
	if err != nil || repo.reads != 0 || out.Wallet != repo.item || out.TON != 123 || out.CheckedAt.IsZero() {
		t.Fatalf("added overview: %+v, %v", out, err)
	}
	if out.Jettons.USDT != "5.25" || !out.Jettons.More || out.Jettons.Hidden != 3 || !slices.Equal(out.Jettons.Tokens, p.tokens.Tokens[3:6]) {
		t.Fatalf("preview: %+v", out.Jettons)
	}
	addr := repo.item.Address
	if !slices.Equal(p.addresses, []string{addr, addr, addr, addr}) {
		t.Fatal("expected TON, two portfolio pages and the USDT fallback")
	}
	page, err := s.Tokens(ctx, 42, out.Wallet.ID, 1)
	if err != nil || page.Page != 1 || page.Jettons.Hidden != 3 || page.Wallet != repo.item || len(page.Jettons.Tokens) != 4 || p.usdCalls != 1 || !slices.Equal(p.pages, []int{0, 1, 1}) {
		t.Fatalf("next page: %+v, %v", page, err)
	}
	p.tokens.USDT = "10"
	page, err = s.Tokens(ctx, 42, out.Wallet.ID, 0)
	if err != nil || page.Jettons.USDT != "10" || len(page.Jettons.Tokens) != 4 || p.usdCalls != 1 {
		t.Fatalf("first page: %+v, %v", page, err)
	}
	p.tokens.More = false
	p.tokens.USDT = ""
	out, err = s.Overview(ctx, 42, out.Wallet.ID)
	if err != nil || !out.Jettons.More || p.usdCalls != 1 {
		t.Fatal("preview truncation should enable navigation without triggering a USDT lookup")
	}
}

func TestPartialBalances(t *testing.T) {
	ctx := t.Context()
	repo := &testRepo{}
	p := &testProvider{tokens: wallet.JettonPage{More: true, Tokens: []wallet.Jetton{{Symbol: "A"}}},
		tonErr: wallet.ErrNoBalanceData, usdErr: wallet.ErrRateLimited}
	for i := range p.tokens.Tokens {
		p.tokens.Tokens[i].Master = fmt.Sprintf("0:%064x", i+1)
	}
	s := NewBalanceService(NewWalletService(repo, 1), p, nil)
	out, err := s.AddAndOverview(ctx, 42, friendly)
	if err != nil || out.TONErr != p.tonErr || out.JettonErr != nil || !out.Jettons.USDTUnavailable || len(out.Jettons.Tokens) != 1 || out.CheckedAt.IsZero() {
		t.Fatalf("only jettons available: %+v, %v", out, err)
	}
	p.tonErr, p.tokenErr = nil, context.DeadlineExceeded
	out, err = s.Overview(ctx, 42, repo.item.ID)
	if err != nil || out.TONErr != nil || out.TON != 123 || out.JettonErr != p.tokenErr || out.CheckedAt.IsZero() {
		t.Fatalf("only TON available: %+v, %v", out, err)
	}
	p.tonErr = wallet.ErrRateLimited
	out, err = s.Overview(ctx, 42, repo.item.ID)
	if err != nil || out.TONErr != p.tonErr || out.JettonErr != p.tokenErr || !out.CheckedAt.IsZero() || p.usdCalls != 1 {
		t.Fatalf("both unavailable: %+v, %v", out, err)
	}
}
