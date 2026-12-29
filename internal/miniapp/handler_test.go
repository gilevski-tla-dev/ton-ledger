package miniapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

const testToken = "1234:test_bot"

func signed(user string, at time.Time) string {
	date := strconv.FormatInt(at.Unix(), 10)
	key := hmac.New(sha256.New, []byte("WebAppData"))
	key.Write([]byte(testToken))
	mac := hmac.New(sha256.New, key.Sum(nil))
	mac.Write([]byte("auth_date=" + date + "\nuser=" + user))
	return "tma user=" + url.QueryEscape(user) + "&auth_date=" + date + "&hash=" + hex.EncodeToString(mac.Sum(nil))
}

func get(handler http.Handler, path, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Authorization", auth)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	return rec
}

func TestSessionRequired(t *testing.T) {
	h := Handler(testToken, nil, nil)
	now := time.Now()
	const user = `{"id":42}`
	for _, auth := range []string{
		"", "tma invalid", signed(user, now) + "0", signed("null", now),
		signed(user, now.Add(-61*time.Minute)), signed(user, now.Add(time.Minute)),
	} {
		for _, path := range []string{"/api/wallets", "/api/wallets/1"} {
			rec := get(h, path, auth)
			if rec.Code != 401 || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("bad session on %s: %d", path, rec.Code)
			}
		}
	}
}

type stub struct{}

func (stub) List(_ context.Context, user int64) (service.WalletList, error) {
	if user != 42 {
		return service.WalletList{}, nil
	}
	return service.WalletList{Items: []wallet.Wallet{{
		ID: 9007199254740993, Label: "Main", DisplayAddress: "UQ-display", Address: "raw",
		Network: wallet.Network{Chain: "ton", Environment: "mainnet"},
	}}}, nil
}

func (stub) Portfolio(_ context.Context, user, id int64) (service.Overview, error) {
	if user != 42 || id != 9007199254740993 {
		return service.Overview{}, wallet.ErrNotFound
	}
	return service.Overview{
		NativeErr: errors.New("private upstream error"),
		Tokens: wallet.TokenPage{
			Pinned: wallet.Asset{Symbol: "USDT", Contract: "master", DisplayContract: "EQ-master", Amount: "12.123456"},
			Items:  []wallet.Asset{{Symbol: "USDT", Contract: "other", BaseUnits: true, Amount: "9007199254740993"}},
			More:   true,
		},
		USD: service.Valuation{Total: "12.12", Partial: true, OldestStale: time.Unix(100, 0).UTC(),
			Values: map[string]string{"master": "12.12"}},
	}, nil
}

func TestWalletScopeAndPrecision(t *testing.T) {
	h := Handler(testToken, stub{}, stub{})
	auth := signed(`{"id":42}`, time.Now())
	rec := get(h, "/api/wallets?user=99", auth)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"id":"9007199254740993"`) ||
		strings.Contains(rec.Body.String(), "raw") || !strings.Contains(rec.Body.String(), "UQ-display") {
		t.Fatalf("invalid wallet list: %s", rec.Body)
	}
	const path = "/api/wallets/9007199254740993"
	other := signed(`{"id":99}`, time.Now())
	if rec := get(h, path+"?user=42", other); rec.Code != 404 {
		t.Fatalf("other user's subscription: %d", rec.Code)
	}
	rec = get(h, path, auth)
	var b balance
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "private") || json.Unmarshal(rec.Body.Bytes(), &b) != nil ||
		!b.Partial || !b.More || b.StaleAt == "" || b.Total != "12.12" || len(b.Assets) != 2 ||
		b.Assets[0].Kind != "pinned" || b.Assets[0].Contract != "EQ-master" || b.Assets[0].USD != "12.12" ||
		b.Assets[1].Kind != "jetton" || !b.Assets[1].BaseUnits || b.Assets[1].Amount != "9007199254740993" {
		t.Fatalf("invalid balance: %s", rec.Body)
	}
}
