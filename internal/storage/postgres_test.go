//go:build integration

package storage

import (
	"context"
	"crypto/rand"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/config"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

func isolatedSchema(t *testing.T) func(context.Context) (*Store, error) {
	t.Helper()
	t.Chdir("../..")
	settings, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	admin, err := Open(ctx, settings.PostgresPort, settings.PostgresPassword)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := pgx.Identifier{"test_" + rand.Text()}.Sanitize()
	if _, err := admin.pool.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.pool.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := localConfig(settings.PostgresPort, settings.PostgresPassword)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	return func(ctx context.Context) (*Store, error) { return open(ctx, cfg) }
}

func TestPostgresRestart(t *testing.T) {
	checkPersistence(t, isolatedSchema(t))
}

func TestUpgradeTONSubscriptions(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	connect := isolatedSchema(t)
	store, err := connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, store.pool, files, goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Language(ctx, 42); err != nil {
		t.Fatal(err)
	}
	raw := "0:" + strings.Repeat("a", 64)
	var id int64
	err = store.pool.QueryRowContext(ctx, `
        WITH legacy AS (INSERT INTO wallet_addresses(address) VALUES ($1) RETURNING id)
        INSERT INTO wallet_subscriptions(telegram_id,address_id,label)
        SELECT 42,id,'legacy' FROM legacy RETURNING id`, raw).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetWallet(ctx, 42, id)
	if err != nil || got.Network != ton.Mainnet || got.Address != raw || got.Label != "legacy" || got.ID != id {
		t.Fatalf("legacy subscription: %+v, %v", got, err)
	}
	allow := func(int64) error { return nil }
	if _, err := store.InsertWallet(ctx, 42, ton.Mainnet, raw, allow); err != wallet.ErrDuplicate {
		t.Fatalf("duplicate: %v", err)
	}
	networks := []wallet.Network{ton.Mainnet, {Chain: "other", Environment: "mainnet"}, {Chain: "other", Environment: "testnet"}}
	for _, network := range networks[1:] {
		if _, err := store.InsertWallet(ctx, 42, network, raw, allow); err != nil {
			t.Fatal(err)
		}
	}
	list, err := store.ListWallets(ctx, 42)
	if err != nil || len(list) != len(networks) {
		t.Fatalf("list: %+v %v", list, err)
	}
	for i, w := range list {
		if w.Network != networks[i] || w.Address != raw {
			t.Fatal(w)
		}
	}
}
