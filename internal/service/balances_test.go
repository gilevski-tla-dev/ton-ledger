package service

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type testProvider struct {
	tokens                   ton.JettonPage
	tonErr, tokenErr, usdErr error
	addresses                []string
	pages                    []int
	usdCalls                 int
}

func (p *testProvider) Balance(_ context.Context, address string) (ton.NanoTON, error) {
	p.addresses = append(p.addresses, address)
	return 123, p.tonErr
}

func (p *testProvider) Jettons(_ context.Context, address string, page, size int) (ton.JettonPage, error) {
	p.addresses = append(p.addresses, address)
	p.pages = append(p.pages, page)
	if size == 100 && page > 0 {
		return ton.JettonPage{}, context.DeadlineExceeded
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
	s := NewBalanceService(NewWalletService(repo, 1, testRegistry(t, provider, nil)))
	if _, err := s.AddAndOverview(ctx, 42, ton.Mainnet, "invalid"); err != wallet.ErrAddress {
		t.Fatalf("invalid input: %v", err)
	}
	repo.item = wallet.Wallet{ID: 7, Network: ton.Mainnet, Address: friendly}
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
	p := &testProvider{tokens: ton.JettonPage{
		More:   true,
		Tokens: []wallet.Asset{{Scam: true}, {Invalid: true}, {NSFW: true}, {Symbol: "A"}, {Symbol: "B"}, {Symbol: "C"}, {Symbol: "D"}},
	}}
	for i := range p.tokens.Tokens {
		p.tokens.Tokens[i].Contract = fmt.Sprintf("0:%064x", i+1)
	}
	s := NewBalanceService(NewWalletService(repo, 1, testRegistry(t, p, nil)))
	out, err := s.AddAndOverview(ctx, 42, ton.Mainnet, friendly)
	if err != nil || repo.reads != 0 || out.Wallet.ID != repo.item.ID || out.Wallet.Address != repo.item.Address || out.Wallet.DisplayAddress != ton.DisplayAddress(repo.item.Address) || out.Native.Amount != "0.000000123" || out.CheckedAt.IsZero() {
		t.Fatalf("added overview: %+v, %v", out, err)
	}
	if out.Tokens.Pinned.Amount != "5.25" || !out.Tokens.More || out.Tokens.Hidden != 3 || out.Tokens.Items[0].Symbol != "A" || out.Tokens.Items[2].Symbol != "C" {
		t.Fatalf("preview: %+v", out.Tokens)
	}
	addr := repo.item.Address
	if !slices.Equal(p.addresses, []string{addr, addr, addr, addr}) {
		t.Fatal("expected TON, two portfolio pages and the USDT fallback")
	}
	page, err := s.Tokens(ctx, 42, out.Wallet.ID, 1)
	if err != nil || page.Page != 1 || page.Tokens.Hidden != 3 || page.Wallet != out.Wallet || len(page.Tokens.Items) != 4 || p.usdCalls != 1 || !slices.Equal(p.pages, []int{0, 1, 1}) {
		t.Fatalf("next page: %+v, %v", page, err)
	}
	p.tokens.USDT = "10"
	page, err = s.Tokens(ctx, 42, out.Wallet.ID, 0)
	if err != nil || page.Tokens.Pinned.Amount != "10" || len(page.Tokens.Items) != 4 || p.usdCalls != 1 {
		t.Fatalf("first page: %+v, %v", page, err)
	}
	p.tokens.More = false
	p.tokens.USDT = ""
	out, err = s.Overview(ctx, 42, out.Wallet.ID)
	if err != nil || !out.Tokens.More || p.usdCalls != 1 {
		t.Fatal("preview truncation should enable navigation without triggering a USDT lookup")
	}
}

func TestPartialBalances(t *testing.T) {
	ctx := t.Context()
	repo := &testRepo{}
	p := &testProvider{tokens: ton.JettonPage{More: true, Tokens: []wallet.Asset{{Symbol: "A"}}},
		tonErr: wallet.ErrNoBalanceData, usdErr: wallet.ErrRateLimited}
	for i := range p.tokens.Tokens {
		p.tokens.Tokens[i].Contract = fmt.Sprintf("0:%064x", i+1)
	}
	s := NewBalanceService(NewWalletService(repo, 1, testRegistry(t, p, nil)))
	out, err := s.AddAndOverview(ctx, 42, ton.Mainnet, friendly)
	if err != nil || out.NativeErr != p.tonErr || out.TokenErr != nil || !out.Tokens.PinnedUnavailable || len(out.Tokens.Items) != 1 || out.CheckedAt.IsZero() {
		t.Fatalf("only jettons available: %+v, %v", out, err)
	}
	p.tonErr, p.tokenErr = nil, context.DeadlineExceeded
	out, err = s.Overview(ctx, 42, repo.item.ID)
	if err != nil || out.NativeErr != nil || out.Native.Amount != "0.000000123" || out.TokenErr != p.tokenErr || out.CheckedAt.IsZero() {
		t.Fatalf("only TON available: %+v, %v", out, err)
	}
	p.tonErr = wallet.ErrRateLimited
	out, err = s.Overview(ctx, 42, repo.item.ID)
	if err != nil || out.NativeErr != p.tonErr || out.TokenErr != p.tokenErr || !out.CheckedAt.IsZero() || p.usdCalls != 1 {
		t.Fatalf("both unavailable: %+v, %v", out, err)
	}
}

func TestFilterCanonicalContracts(t *testing.T) {
	source := wallet.TokenPage{
		Pinned: wallet.Asset{Contract: "featured", Amount: "1"},
		Items: []wallet.Asset{
			{Contract: wallet.Native, Amount: "10"},
			{Contract: "", Amount: "10"},
			{Contract: "featured", Amount: "1"},
			{Contract: "valid", Amount: "2"},
		},
	}
	got := filter(source)
	if got.Hidden != 2 || len(got.Items) != 1 || got.Items[0].DisplayContract != "valid" || got.Pinned.Contract != "featured" {
		t.Fatalf("unexpected tokens: %+v", got)
	}
	if source.Items[3].DisplayContract != "" {
		t.Fatal("modified provider slice")
	}
	prices := fixedPrices{wallet.Native: {PriceUSD: "3"}, "valid": {PriceUSD: "2"}, "featured": {PriceUSD: "1"}}
	v := value(t.Context(), prices, &Overview{Native: wallet.Balance{Amount: "2"}}, got)
	if v.Partial || v.Total != "11.00" {
		t.Fatal(v)
	}
}
