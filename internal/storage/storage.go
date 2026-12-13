// Package storage persists Telegram preferences and wallet subscriptions in PostgreSQL.
package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/storage/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	pool    *sql.DB
	queries *db.Queries
}

// Open shares one pgx-backed connection pool between Goose and sqlc.
func Open(ctx context.Context, port uint16, password string) (*Store, error) {
	cfg, err := localConfig(port, password)
	if err != nil {
		return nil, err
	}
	return open(ctx, cfg)
}

func localConfig(port uint16, password string) (*pgx.ConnConfig, error) {
	if password == "" {
		return nil, errors.New("POSTGRES_PASSWORD is required")
	}
	cfg, err := pgx.ParseConfig(fmt.Sprintf("host=127.0.0.1 port=%d dbname=ton_ledger user=ton_ledger sslmode=disable", port))
	if err != nil {
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	cfg.Password = password
	cfg.ConnectTimeout = 5 * time.Second
	return cfg, nil
}

func open(ctx context.Context, cfg *pgx.ConnConfig) (*Store, error) {
	pool := stdlib.OpenDB(*cfg)
	pool.SetMaxOpenConns(8)
	pool.SetMaxIdleConns(4)
	if err := pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, errors.New("cannot reach PostgreSQL, check make db-up, port and credentials")
	}
	return &Store{pool: pool, queries: db.New(pool)}, nil
}

func (s *Store) Close() error { return s.pool.Close() }

func (s *Store) Migrate(ctx context.Context) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return errors.New("cannot open embedded migrations")
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, s.pool, files, goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return errors.New("cannot load embedded migrations")
	}
	if _, err := provider.Up(ctx); err != nil {
		return errors.New("failed to apply PostgreSQL migrations")
	}
	return nil
}

// Language registers new users without overwriting a concurrent language change.
func (s *Store) Language(ctx context.Context, id int64) (i18n.Language, error) {
	code, err := s.queries.GetLanguage(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		if err := s.queries.CreateUser(ctx, id); err != nil {
			return "", err
		}
		code, err = s.queries.GetLanguage(ctx, id)
	}
	return i18n.Language(code), err
}

func (s *Store) SetLanguage(ctx context.Context, id int64, lang i18n.Language) error {
	return s.queries.SetLanguage(ctx, db.SetLanguageParams{TelegramID: id, Language: string(lang)})
}
