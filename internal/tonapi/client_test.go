package tonapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestBatch(t *testing.T) {
	c := New("test-token")
	c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		if req.Method != "GET" || req.URL.Host != "tonapi.io" || req.URL.Path != "/v2/rates" || len(q) != 2 || q.Get("tokens") != "gram,"+ton.USDTMaster || q.Get("currencies") != "usd" || req.Header.Get("Authorization") != "Bearer test-token" {
			t.Fatal("unexpected rates request")
		}
		body := `{"rates":{"GRAM":{"prices":{"USD":3.00000000000000001}},"EQCxE6mUtQJKFnGfaROTKOt1lZbDiiX1kCixRv7Nw2Id_sDs":{"prices":{"USD":0.997}},"USDT":{"prices":{"USD":42}}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	out, err := c.GetPrices(t.Context(), []string{wallet.Native, ton.USDTMaster})
	if err != nil || len(out) != 2 || out[wallet.Native].PriceUSD != "3.00000000000000001" || out[ton.USDTMaster].PriceUSD != "0.997" {
		t.Fatalf("rates %v %v", out, err)
	}
	if _, err := c.GetPrices(t.Context(), []string{"fake"}); err != wallet.ErrAddress {
		t.Fatal("accepted symbol")
	}
	if _, err := c.GetPrices(t.Context(), make([]string, 101)); err == nil {
		t.Fatal("oversized batch")
	}
}

func TestPublicRates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		calls := 0
		c.http.Transport = transport(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.Header.Get("Authorization") != "" {
				t.Fatal("unexpected authorization")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"rates":{"TON":{"prices":{"usd":1.2e-8}}}}`))}, nil
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if got, err := c.GetPrices(ctx, []string{wallet.Native}); err != nil || got[wallet.Native].PriceUSD != "1.2e-8" {
			t.Fatal(got, err)
		}
		if _, err := c.GetPrices(ctx, []string{wallet.Native}); err != wallet.ErrRateLimited || calls != 1 {
			t.Fatal("public limit bypassed")
		}
	})
}

func TestInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{429, ""}, {500, ""}, {200, "{}"}, {200, `{"rates":null}`}, {200, strings.Repeat("x", 1<<20+1)},
	} {
		c := New("test")
		c.http.Transport = transport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		if _, err := c.GetPrices(t.Context(), []string{wallet.Native}); err == nil {
			t.Fatal("invalid response treated as unknown price")
		}
	}
}
