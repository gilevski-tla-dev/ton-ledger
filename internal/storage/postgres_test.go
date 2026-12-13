//go:build integration

package storage

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/config"
	"github.com/jackc/pgx/v5"
)

func TestPostgresRestart(t *testing.T) {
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
	defer admin.Close()
	schema := pgx.Identifier{"test_" + rand.Text()}.Sanitize()
	if _, err := admin.pool.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.pool.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := localConfig(settings.PostgresPort, settings.PostgresPassword)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = schema
	checkPersistence(t, func(ctx context.Context) (*Store, error) { return open(ctx, cfg) })
}
