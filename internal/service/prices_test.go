package service

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/cache"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type rateFunc func(context.Context, []string) (map[string]wallet.Quote, error)

func (f rateFunc) GetPrices(ctx context.Context, a []string) (map[string]wallet.Quote, error) {
	return f(ctx, a)
}

func testPrices(f rateFunc) *PriceService {
	return NewPriceService(ton.Mainnet, f, cache.NewFallback(nil), time.Minute, 5*time.Minute)
}

func TestPriceAgesAndNegativeCache(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		calls := 0
		s := testPrices(func(_ context.Context, a []string) (map[string]wallet.Quote, error) {
			calls++
			if calls > 1 {
				return nil, wallet.ErrRateLimited
			}
			if !slices.Equal(a, []string{"ton", "unknown"}) {
				t.Fatalf("batch %v", a)
			}
			return map[string]wallet.Quote{"ton": {PriceUSD: "3.125"}}, nil
		})
		get := func() wallet.Quote {
			prices := s.Prices(ctx, []string{"ton", "unknown", "ton"})
			if _, ok := prices["unknown"]; ok {
				t.Fatal("missing price supplied")
			}
			return prices["ton"]
		}
		first := get()
		if first.Stale || first.PriceUSD != "3.125" {
			t.Fatal(first)
		}
		time.Sleep(59 * time.Second)
		if get() != first || calls != 1 {
			t.Fatal("fresh or negative cache missed")
		}
		time.Sleep(time.Second)
		if q := get(); !q.Stale || q.UpdatedAt != first.UpdatedAt || calls != 2 {
			t.Fatalf("at TTL %+v (%d calls)", q, calls)
		}
		time.Sleep(239 * time.Second)
		if q := get(); !q.Stale || q.PriceUSD != "3.125" {
			t.Fatal(q)
		}
		time.Sleep(time.Second)
		if get().PriceUSD != "" {
			t.Fatal("stale quote survived five minutes")
		}
	})
}

func TestRefreshAndMalformedPrices(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		value := "0.5"
		s := testPrices(func(context.Context, []string) (map[string]wallet.Quote, error) {
			return map[string]wallet.Quote{"ton": {PriceUSD: value}}, nil
		})
		get := func() wallet.Quote { return s.Prices(t.Context(), []string{"ton"})["ton"] }
		get()
		time.Sleep(time.Minute)
		for _, bad := range []string{"-2", "0", "NaN", "1e999999999", "1/2"} {
			value = bad
			if q := get(); q.PriceUSD != "0.5" || !q.Stale {
				t.Fatalf("bad refresh %s: %+v", bad, q)
			}
		}
		value = "1.25e-7"
		if q := get(); q.PriceUSD != value || q.Stale {
			t.Fatal(q)
		}
	})
}

func TestConcurrentWallets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		release := make(chan struct{})
		s := testPrices(func(_ context.Context, a []string) (map[string]wallet.Quote, error) {
			calls.Add(1)
			<-release
			out := map[string]wallet.Quote{}
			for _, asset := range a {
				out[asset] = wallet.Quote{PriceUSD: "2"}
			}
			return out, nil
		})
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				if len(s.Prices(t.Context(), []string{"ton", "usdt"})) != 2 {
					t.Error("missing shared results")
				}
			})
		}
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if len(s.Prices(ctx, []string{"ton"})) != 0 {
			t.Fatal("canceled waiter")
		}
		close(release)
		wg.Wait()
		if calls.Load() != 1 {
			t.Fatalf("%d provider calls", calls.Load())
		}
	})
}

func TestBatchOnlyMisses(t *testing.T) {
	var batches [][]string
	s := testPrices(func(_ context.Context, a []string) (map[string]wallet.Quote, error) {
		batches = append(batches, slices.Clone(a))
		out := map[string]wallet.Quote{}
		for _, asset := range a {
			out[asset] = wallet.Quote{PriceUSD: "2"}
		}
		return out, nil
	})
	var first []string
	for i := range 100 {
		first = append(first, strconv.Itoa(i))
	}
	s.Prices(t.Context(), first)
	next := append([]string{"new1"}, first...)
	next = append(next, "new2")
	got := s.Prices(t.Context(), next)
	if len(got) != 102 || len(batches) != 2 || !slices.Equal(batches[1], []string{"new1", "new2"}) {
		t.Fatalf("expected one batch of misses, got %v", batches)
	}
}
