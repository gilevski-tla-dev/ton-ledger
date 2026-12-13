package toncenter

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

func row(master, amount string) string {
	return fmt.Sprintf(`{"owner":%q,"jetton":%q,"balance":%q}`, zero, master, amount)
}

func TestJettonAmounts(t *testing.T) {
	master, err := wallet.Normalize("EQCxE6mUtQJKFnGfaROTKOt1lZbDiiX1kCixRv7Nw2Id_sDs")
	if err != nil || master != usdtMaster {
		t.Fatal("unexpected USDT master")
	}
	const pi = "0:D400E15559081B75BC8EABB51F4657C733533333DBAD70C85954961DE8094282"
	const fake = "0:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const spam = "0:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const unknown = "0:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	rows := []string{row(pi, "2434800343240262"), row(strings.ToUpper(usdtMaster), "1148706574"), row(fake, "1"), row(spam, "123"), row(unknown, "123456789012345678901234567890"), row(zero, "0")}
	data := fmt.Sprintf(`{"jetton_wallets":[%s],"metadata":{
 %q:{"token_info":[{"type":"jetton_masters","valid":true,"symbol":"PI","extra":{"decimals":"9"}}]},
 %q:{"token_info":[{"type":"jetton_masters","valid":true,"symbol":"USDT","extra":{"decimals":6}}]},
 %q:{"token_info":[{"type":"jetton_masters","valid":true,"is_scam":true}]},
 %q:{"token_info":[{"type":"jetton_masters","valid":true,"symbol":"click.me","extra":{"decimals":"999"}}]}
 }}`, strings.Join(rows, ","), pi, fake, spam, unknown)
	page, err := decodeJettons(strings.NewReader(data), zero, false)
	if err != nil || page.USDT != "1148.706574" || page.Hidden != 1 || page.More || len(page.Tokens) != 3 {
		t.Fatalf("page %+v error %v", page, err)
	}
	if got := page.Tokens[0]; got.Amount != "2434800.343240262" || got.Symbol != "PI" || got.BaseUnits {
		t.Fatalf("jetton %+v", got)
	}
	if got := page.Tokens[1]; got.Amount != "0.000001" || got.Symbol != "" {
		t.Fatal("untrusted USDT symbol or wrong decimals")
	}
	if got := page.Tokens[2]; got.Amount != "123456789012345678901234567890" || !got.BaseUnits || got.Symbol != "" {
		t.Fatal("invalid metadata affected amount")
	}
}

func TestJettonValidation(t *testing.T) {
	for _, bad := range []string{"{}", `{"jetton_wallets":null}`, `{"jetton_wallets":[{}]}`,
		`{"jetton_wallets":[` + row(zero, "-1") + `]}`,
		`{"jetton_wallets":[` + row(zero, "1.2") + `]}`,
		`{"jetton_wallets":[` + row("invalid", "5") + `]}`,
		`{"jetton_wallets":[` + strings.Replace(row(usdtMaster, "1"), zero, usdtMaster, 1) + `]}`,
	} {
		if _, err := decodeJettons(strings.NewReader(bad), zero, false); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := decodeJettons(strings.NewReader(`{"jetton_wallets":[`+row(zero, "1")+`]}`), zero, true); err == nil {
		t.Error("wrong master for USDT lookup")
	}
	page, err := decodeJettons(strings.NewReader(`{"jetton_wallets":[]}`), zero, false)
	if err != nil || page.More || len(page.Tokens) != 0 || page.USDT != "" {
		t.Error("empty portfolio")
	}
}

func TestPublicWalletRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("")
		var last time.Time
		calls := 0
		c.http.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
			if time.Since(last) < time.Second {
				t.Error("requests not spaced")
			}
			last = time.Now()
			calls++
			q := req.URL.Query()
			if calls > 1 && (req.URL.Path != "/api/v3/jetton/wallets" || q.Get("owner_address") != zero || q.Get("exclude_zero_balance") != "true") {
				t.Error("unexpected token query")
			}
			var body string
			switch calls {
			case 1:
				body = `{"accounts":[{"address":"` + zero + `","balance":"5"}]}`
			case 2:
				if q.Get("offset") != "0" || q.Get("limit") != "9" {
					t.Error("wrong first page")
				}
				rows := []string{}
				for i := 1; i <= 9; i++ {
					rows = append(rows, row(fmt.Sprintf("0:%064x", i), "1"))
				}
				body = `{"jetton_wallets":[` + strings.Join(rows, ",") + `]}`
			case 3:
				if q.Get("jetton_address") != usdtMaster || q.Get("limit") != "1" {
					t.Error("missing direct USDT lookup")
				}
				body = `{"jetton_wallets":[` + row(usdtMaster, "1250000") + `]}`
			case 4:
				if q.Get("offset") != "8" {
					t.Error("wrong next page")
				}
				body = `{"jetton_wallets":[` + row(fmt.Sprintf("0:%064x", 9), "1") + `]}`
			default:
				t.Error("extra request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
		defer cancel()
		if amount, err := c.Balance(ctx, zero); err != nil || amount != 5 {
			t.Fatal("TON request failed")
		}
		first, err := c.Jettons(ctx, zero, 0)
		if err != nil || !first.More || first.USDT != "1.25" || len(first.Tokens) != 8 {
			t.Fatalf("overview %+v, %v", first, err)
		}
		next, err := c.Jettons(ctx, zero, 1)
		if err != nil || next.More || len(next.Tokens) != 1 || calls != 4 {
			t.Fatalf("page %+v, %v", next, err)
		}
	})
}
