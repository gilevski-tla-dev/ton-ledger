package storage

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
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
}
