package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/toncenter"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

func TestNoPassword(t *testing.T) {
	if _, err := Open(t.Context(), 5432, ""); err == nil || !strings.Contains(err.Error(), "POSTGRES_PASSWORD") {
		t.Fatal("expected a missing password error")
	}
}

func TestConnectionErrorIsSafe(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Open(ctx, 5432, "sensitive"); err == nil || strings.Contains(err.Error(), "sensitive") {
		t.Fatal("expected a sanitized connection error")
	}
}

// Exercise two independent pools against the same database, as at bot restart.
func checkPersistence(t *testing.T, connect func(context.Context) (*Store, error)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	start := func() *Store {
		t.Helper()
		store, err := connect(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Migrate(ctx); err != nil {
			store.Close()
			t.Fatal(err)
		}
		return store
	}
	check := func(store *Store, id int64, want i18n.Language) {
		t.Helper()
		got, err := store.Language(ctx, id)
		if err != nil || got != want {
			t.Fatalf("language = %q, want %q, error %v", got, want, err)
		}
	}
	const first, second int64 = 12345678901, 12345678902
	s := start()
	defer s.Close()
	check(s, first, i18n.English)
	if err := s.SetLanguage(ctx, first, i18n.Russian); err != nil {
		t.Fatal(err)
	}
	check(s, second, i18n.English)
	const zero = "EQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAM9c"
	wallets := service.NewWalletService(s, 1, storageNetworks(t))
	original, err := wallets.Add(ctx, first, ton.Mainnet, zero)
	if err != nil {
		t.Fatal(err)
	}
	if err := wallets.Rename(ctx, first, original.ID, " Мой "); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = start()
	defer s.Close()
	check(s, first, i18n.Russian)
	check(s, second, i18n.English)
	if err := s.SetLanguage(ctx, first, "xx"); err == nil {
		t.Fatal("accepted invalid language")
	}
	check(s, first, i18n.Russian)
	if err := s.SetLanguage(ctx, first, i18n.English); err != nil {
		t.Fatal(err)
	}
	check(s, first, i18n.English)
	// A user may tap a button on an old message before the first /start.
	if err := s.SetLanguage(ctx, second+1, i18n.Russian); err != nil {
		t.Fatal(err)
	}
	check(s, second+1, i18n.Russian)
	var count int
	if err := s.pool.QueryRowContext(ctx, "SELECT count(*) FROM telegram_users").Scan(&count); err != nil || count != 3 {
		t.Fatalf("unexpected row count %d, error %v", count, err)
	}
	checkWallets(t, ctx, s, first, second, original)
}

func checkWallets(t *testing.T, ctx context.Context, s *Store, first, second int64, original wallet.Wallet) {
	t.Helper()
	raw := "0:" + strings.Repeat("0", 64)
	wallets := service.NewWalletService(s, 1, storageNetworks(t))
	list, err := wallets.List(ctx, first)
	items := list.Items
	if err != nil || len(items) != 1 || items[0].Label != "Мой" || items[0].Address != raw || items[0].ID != original.ID {
		t.Fatalf("restart: %+v %v", items, err)
	}
	for _, input := range []string{raw, "UQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAJKZ"} {
		if _, err := wallets.Add(ctx, first, ton.Mainnet, input); !errors.Is(err, wallet.ErrDuplicate) {
			t.Fatalf("duplicate: %v", err)
		}
	}
	other, err := wallets.Add(ctx, second, ton.Mainnet, raw)
	if err != nil || other.ID == original.ID {
		t.Fatalf("shared address: %v", err)
	}
	if _, err := wallets.Get(ctx, second, original.ID); err != wallet.ErrNotFound {
		t.Fatalf("foreign read: %v", err)
	}
	if err := wallets.Rename(ctx, second, original.ID, "x"); err != wallet.ErrNotFound {
		t.Fatalf("foreign rename: %v", err)
	}
	if err := wallets.Remove(ctx, second, original.ID); err != wallet.ErrNotFound {
		t.Fatalf("foreign delete: %v", err)
	}
	if err := wallets.Remove(ctx, first, original.ID); err != nil {
		t.Fatal(err)
	}
	if err := wallets.Remove(ctx, first, original.ID); err != wallet.ErrNotFound {
		t.Fatalf("replayed delete: %v", err)
	}
	if got, err := wallets.Get(ctx, second, other.ID); err != nil || got != other {
		t.Fatalf("other subscription changed: %+v %v", got, err)
	}
	results := make(chan error, 2)
	for _, digit := range []string{"1", "2"} {
		go func() { _, err := wallets.Add(ctx, first, ton.Mainnet, "0:"+strings.Repeat(digit, 64)); results <- err }()
	}
	a, b := <-results, <-results
	if !(a == wallet.ErrLimit && b == nil || b == wallet.ErrLimit && a == nil) {
		t.Fatalf("concurrent limit: %v %v", a, b)
	}
	var count int
	if err := s.pool.QueryRowContext(ctx, "SELECT count(*) FROM wallet_addresses").Scan(&count); err != nil || count != 2 {
		t.Fatalf("unexpected address count %d %v", count, err)
	}
}

func storageNetworks(t *testing.T) *blockchain.Registry {
	t.Helper()
	r, err := blockchain.NewRegistry(blockchain.Entry{Provider: ton.New(toncenter.New(""))})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
