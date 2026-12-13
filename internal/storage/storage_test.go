package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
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
	original, err := s.AddWallet(ctx, first, zero, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RenameWallet(ctx, first, original.ID, " Мой "); err != nil {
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
	items, err := s.ListWallets(ctx, first)
	if err != nil || len(items) != 1 || items[0].Label != "Мой" || items[0].Address != raw || items[0].ID != original.ID {
		t.Fatalf("restart: %+v %v", items, err)
	}
	for _, input := range []string{raw, "UQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAJKZ"} {
		if _, err := s.AddWallet(ctx, first, input, 1); !errors.Is(err, wallet.ErrDuplicate) {
			t.Fatalf("duplicate: %v", err)
		}
	}
	other, err := s.AddWallet(ctx, second, raw, 1)
	if err != nil || other.ID == original.ID {
		t.Fatalf("shared address: %v", err)
	}
	if _, err := s.GetWallet(ctx, second, original.ID); err != wallet.ErrNotFound {
		t.Fatalf("foreign read: %v", err)
	}
	if err := s.RenameWallet(ctx, second, original.ID, "x"); err != wallet.ErrNotFound {
		t.Fatalf("foreign rename: %v", err)
	}
	if err := s.RemoveWallet(ctx, second, original.ID); err != wallet.ErrNotFound {
		t.Fatalf("foreign delete: %v", err)
	}
	if err := s.RemoveWallet(ctx, first, original.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveWallet(ctx, first, original.ID); err != wallet.ErrNotFound {
		t.Fatalf("replayed delete: %v", err)
	}
	if got, err := s.GetWallet(ctx, second, other.ID); err != nil || got != other {
		t.Fatalf("other subscription changed: %+v %v", got, err)
	}
	results := make(chan error, 2)
	for _, digit := range []string{"1", "2"} {
		go func() { _, err := s.AddWallet(ctx, first, "0:"+strings.Repeat(digit, 64), 1); results <- err }()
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
