package toncenter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

const zero = "0:0000000000000000000000000000000000000000000000000000000000000000"

func TestBalance(t *testing.T) {
	// Reduced mainnet response for the zero address. Status alone cannot tell
	// us whether the address has funds.
	const sample = `{"accounts":[{"address":"` + zero + `","balance":"10760137794640","status":"uninit","suspended":true}],"metadata":{}}`
	for _, key := range []string{"", "test-api-key"} {
		c := New(key)
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			q := req.URL.Query()
			if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "toncenter.com" || req.URL.Path != "/api/v3/accountStates" || len(q) != 2 || q.Get("address") != zero || q.Get("include_boc") != "false" {
				t.Error("wrong balance request")
			}
			if req.Header.Get("X-API-Key") != key || (key == "" && req.Header.Values("X-API-Key") != nil) {
				t.Error("wrong key header")
			}
			if _, ok := req.Context().Deadline(); !ok {
				t.Error("missing deadline")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(sample))}, nil
		})
		amount, err := c.Balance(t.Context(), "EQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM9c")
		if err != nil || amount != 10760137794640 || amount.String() != "10760.13779464 TON" {
			t.Fatalf("balance = %s, error %v", amount, err)
		}
		limited, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
		_, err = c.Balance(limited, zero)
		cancel()
		if key == "" && (err != wallet.ErrRateLimited || calls != 1) {
			t.Error("anonymous rate limit ignored")
		}
		if key != "" && (err != nil || calls != 2) {
			t.Error("refresh did not issue another request")
		}
	}
}

func TestDecodeBalance(t *testing.T) {
	account := func(n string) string { return fmt.Sprintf(`{"accounts":[{"address":"%s","balance":%s}]}`, zero, n) }
	for input, want := range map[string]string{
		`"0"`: "0 TON", `"1"`: "0.000000001 TON", `"10000000000"`: "10 TON",
		`9007199254740993`: "9007199.254740993 TON", `"18446744073709551615"`: "18446744073.709551615 TON",
	} {
		n, err := decodeBalance(strings.NewReader(account(input)), zero)
		if err != nil || n.String() != want {
			t.Errorf("%s => %s, %v", input, n, err)
		}
	}
	for _, bad := range []string{
		"{}", "bad", account("null"), account("-1"), account("1.2"), account(`"18446744073709551616"`),
		account("0") + " garbage", account("1") + strings.Repeat(" ", 256<<10),
		`{"accounts":[{"address":"` + zero + `"}]}`,
		strings.Replace(account("1"), "0:", "-1:", 1),
		`{"accounts":[{},{}]}`,
	} {
		if _, err := decodeBalance(strings.NewReader(bad), zero); err != errUnavailable {
			t.Errorf("accepted invalid response of length %d", len(bad))
		}
	}
	if _, err := decodeBalance(strings.NewReader(`{"accounts":[]}`), zero); err != wallet.ErrNoBalanceData {
		t.Errorf("empty accounts: %v", err)
	}
}

func TestBalanceErrors(t *testing.T) {
	for _, status := range []int{0, 301, 401, 429, 500} {
		c := New("private-key")
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if status == 0 {
				return nil, errors.New("private-key " + req.URL.String())
			}
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://example.invalid/"}}, Body: io.NopCloser(strings.NewReader("private-key"))}, nil
		})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := c.Balance(ctx, zero); !errors.Is(err, context.Canceled) {
			t.Error("ignored cancellation")
		}
		if _, err := c.Balance(t.Context(), "invalid"); err != wallet.ErrAddress {
			t.Error("invalid address")
		}
		_, err := c.Balance(t.Context(), zero)
		want := errUnavailable
		if status == 429 {
			want = wallet.ErrRateLimited
		}
		if err != want || calls != 1 {
			t.Errorf("status %d: unexpected error or extra request", status)
		}
	}
}
