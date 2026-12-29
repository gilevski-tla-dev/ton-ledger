package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type pagesProvider struct {
	testProvider
	parts []ton.JettonPage
}

func (p *pagesProvider) Jettons(_ context.Context, _ string, page, size int) (ton.JettonPage, error) {
	if size != 100 || page >= len(p.parts) {
		return ton.JettonPage{}, context.DeadlineExceeded
	}
	return p.parts[page], nil
}

func TestWholePortfolio(t *testing.T) {
	var tokens []wallet.Asset
	for i := 1; i <= 100; i++ {
		tokens = append(tokens, wallet.Asset{Contract: fmt.Sprintf("0:%064x", i), Symbol: "REPEAT", Amount: "1"})
	}
	p := &pagesProvider{parts: []ton.JettonPage{
		{Tokens: tokens, More: true},
		{USDT: "10", Tokens: []wallet.Asset{tokens[0], {Contract: "0:" + strings.Repeat("a", 64), Scam: true}}},
	}}
	var batches []int
	prices := testPrices(func(_ context.Context, a []string) (map[string]wallet.Quote, error) {
		batches = append(batches, len(a))
		out := map[string]wallet.Quote{}
		for _, asset := range a {
			price := "0.004"
			switch asset {
			case wallet.Native:
				price = "1000000"
			case ton.USDTMaster:
				price = "0.98"
			}
			out[asset] = wallet.Quote{PriceUSD: price}
		}
		return out, nil
	})
	svc := NewBalanceService(NewWalletService(&testRepo{}, 1, testRegistry(t, p, prices)))
	out, err := svc.AddAndOverview(t.Context(), 42, ton.Mainnet, friendly)
	// 123 nanotons * 1e6 + 100 * .004 + 10 * .98 = 10.323.
	if err != nil || out.USD.Total != "10.32" || out.USD.Partial || len(out.Tokens.Items) != 3 || !out.Tokens.More || out.Tokens.Hidden != 1 || p.usdCalls != 0 {
		t.Fatalf("wallet total %q, partial %v, err %v", out.USD.Total, out.USD.Partial, err)
	}
	if len(batches) != 2 || batches[0] != 100 || batches[1] != 2 || out.USD.Values[ton.USDTMaster] != "9.80" || out.USD.Values[wallet.Native] != "0.12" {
		t.Fatal(batches)
	}
	full, err := svc.Portfolio(t.Context(), 42, out.Wallet.ID)
	if err != nil || len(full.Tokens.Items) != 100 || full.Tokens.More || full.Tokens.Hidden != 1 ||
		full.USD.Total != out.USD.Total || full.Tokens.Pinned.Amount != "10" {
		t.Fatalf("portfolio: %d visible, more %v, total %q, err %v", len(full.Tokens.Items), full.Tokens.More, full.USD.Total, err)
	}
	p.parts = p.parts[:1]
	out, err = svc.Overview(t.Context(), 42, 7)
	if err != nil || !out.USD.Partial || out.USD.Total != "5.67" || p.usdCalls != 1 {
		t.Fatalf("failed next page: %q, %v", out.USD.Total, err)
	}
}

type fixedPrices map[string]wallet.Quote

func (f fixedPrices) Network() wallet.Network                                  { return ton.Mainnet }
func (f fixedPrices) Prices(context.Context, []string) map[string]wallet.Quote { return f }

func TestPartialAndZeroValues(t *testing.T) {
	now := time.Now().UTC()
	prices := fixedPrices{"a": {PriceUSD: "0.001", Stale: true, UpdatedAt: now}}
	page := wallet.TokenPage{Items: []wallet.Asset{
		{Contract: "a", Amount: "123456789012345678901234567895"},
		{Contract: "b", Amount: "42", BaseUnits: true},
		{Contract: "c", Amount: "3"},
	}}
	v := value(t.Context(), prices, &Overview{NativeErr: wallet.ErrNoBalanceData}, page)
	if !v.Partial || v.Total != "123456789012345678901234567.90" || v.Unpriced != 2 || v.OldestStale != now {
		t.Fatal(v)
	}
	v = value(t.Context(), prices, &Overview{Native: wallet.Balance{Amount: "0.00"}}, wallet.TokenPage{})
	if v.Total != "0.00" || v.Partial {
		t.Fatal(v)
	}
	v = value(t.Context(), prices, &Overview{Native: wallet.Balance{Amount: "0"}}, wallet.TokenPage{Pinned: wallet.Asset{Contract: ton.USDTMaster, Amount: "100"}})
	if v.Total != "" || !v.Partial || v.Unpriced != 1 {
		t.Fatal("unknown price reported as zero")
	}
}

func TestTimedOutPortfolioCanBeRefreshed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// 101 assets require two quote batches. Simulate a timeout on the second.
		var tokens []wallet.Asset
		for i := 1; i <= 100; i++ {
			tokens = append(tokens, wallet.Asset{Contract: fmt.Sprintf("0:%064x", i), Amount: "1"})
		}
		p := &pagesProvider{parts: []ton.JettonPage{{Tokens: tokens}}}
		var calls []int
		prices := testPrices(func(ctx context.Context, a []string) (map[string]wallet.Quote, error) {
			calls = append(calls, len(a))
			if len(calls) == 2 {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			out := make(map[string]wallet.Quote)
			for _, asset := range a {
				out[asset] = wallet.Quote{PriceUSD: "1"}
			}
			return out, nil
		})
		svc := NewBalanceService(NewWalletService(&testRepo{}, 1, testRegistry(t, p, prices)))
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
		defer cancel()
		first, err := svc.AddAndOverview(ctx, 42, ton.Mainnet, friendly)
		if err != nil || time.Since(start) != 7*time.Second || !first.USD.Partial || first.USD.Total != "99.00" || first.USD.Unpriced != 1 {
			t.Fatalf("incomplete card: %q, %v", first.USD.Total, err)
		}
		next, err := svc.Overview(t.Context(), 42, first.Wallet.ID)
		if err != nil || next.USD.Partial || next.USD.Total != "100.00" || !slices.Equal(calls, []int{100, 1, 1}) {
			t.Fatalf("refresh: %q, %v, batches %v", next.USD.Total, err, calls)
		}
	})
}
