package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/gilevski-tla-dev/ton-ledger/internal/storage/db"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

func (s *Store) AddWallet(ctx context.Context, user int64, input string, limit int) (wallet.Wallet, error) {
	address, err := wallet.Normalize(input)
	if err != nil {
		return wallet.Wallet{}, err
	}
	tx, err := s.pool.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return wallet.Wallet{}, err
	}
	defer tx.Rollback()
	q := s.queries.WithTx(tx)
	if err := q.CreateUser(ctx, user); err != nil {
		return wallet.Wallet{}, err
	}
	// Serialize additions for this user. The count sees any previous commit
	// after acquiring the lock, even when separate bot processes are running.
	if _, err := q.LockUser(ctx, user); err != nil {
		return wallet.Wallet{}, err
	}
	if err := q.EnsureAddress(ctx, address); err != nil {
		return wallet.Wallet{}, err
	}
	id, err := q.Subscribe(ctx, db.SubscribeParams{TelegramID: user, Address: address})
	if errors.Is(err, sql.ErrNoRows) {
		return wallet.Wallet{}, wallet.ErrDuplicate
	}
	if err != nil {
		return wallet.Wallet{}, err
	}
	// Check after INSERT so an existing wallet is reported even at the limit.
	count, err := q.CountWallets(ctx, user)
	if err != nil {
		return wallet.Wallet{}, err
	}
	if count > int64(limit) {
		return wallet.Wallet{}, wallet.ErrLimit
	}
	if err := tx.Commit(); err != nil {
		return wallet.Wallet{}, err
	}
	return wallet.Wallet{ID: id, Address: address}, nil
}

func (s *Store) ListWallets(ctx context.Context, user int64) ([]wallet.Wallet, error) {
	rows, err := s.queries.ListWallets(ctx, user)
	if err != nil {
		return nil, err
	}
	items := make([]wallet.Wallet, len(rows))
	for i, r := range rows {
		items[i] = wallet.Wallet(r)
	}
	return items, nil
}

func (s *Store) GetWallet(ctx context.Context, user, id int64) (wallet.Wallet, error) {
	row, err := s.queries.GetWallet(ctx, db.GetWalletParams{TelegramID: user, ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return wallet.Wallet{}, wallet.ErrNotFound
	}
	return wallet.Wallet(row), err
}

func (s *Store) RenameWallet(ctx context.Context, user, id int64, input string) error {
	label, err := wallet.Label(input)
	if err != nil {
		return err
	}
	return changed(s.queries.RenameWallet(ctx, db.RenameWalletParams{TelegramID: user, ID: id, Label: label}))
}

func (s *Store) RemoveWallet(ctx context.Context, user, id int64) error {
	return changed(s.queries.RemoveWallet(ctx, db.RemoveWalletParams{TelegramID: user, ID: id}))
}

func changed(n int64, err error) error {
	if err == nil && n == 0 {
		return wallet.ErrNotFound
	}
	return err
}
