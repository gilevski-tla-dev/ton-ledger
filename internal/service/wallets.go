// Package service coordinates wallet subscriptions and balance lookups.
package service

import (
	"context"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// WalletRepository scopes every operation to the user. InsertWallet calls
// checkCount with the post-insert count under the user's lock, before commit.
// A duplicate fails before the check. Any check error rolls the insert back.
type WalletRepository interface {
	InsertWallet(ctx context.Context, user int64, address string, checkCount func(int64) error) (wallet.Wallet, error)
	ListWallets(ctx context.Context, user int64) ([]wallet.Wallet, error)
	GetWallet(ctx context.Context, user, id int64) (wallet.Wallet, error)
	RenameWallet(ctx context.Context, user, id int64, label string) error
	RemoveWallet(ctx context.Context, user, id int64) error
}

type WalletService struct {
	repo  WalletRepository
	limit int
}

func NewWalletService(repo WalletRepository, limit int) *WalletService {
	return &WalletService{repo: repo, limit: limit}
}

func (s *WalletService) Add(ctx context.Context, user int64, input string) (wallet.Wallet, error) {
	address, err := wallet.Normalize(input)
	if err != nil {
		return wallet.Wallet{}, err
	}
	return s.repo.InsertWallet(ctx, user, address, func(count int64) error {
		if count > int64(s.limit) {
			return wallet.ErrLimit
		}
		return nil
	})
}

type WalletList struct {
	Items []wallet.Wallet
	Limit int
}

func (l WalletList) CanAdd() bool { return len(l.Items) < l.Limit }

func (s *WalletService) List(ctx context.Context, user int64) (WalletList, error) {
	items, err := s.repo.ListWallets(ctx, user)
	return WalletList{Items: items, Limit: s.limit}, err
}

func (s *WalletService) Get(ctx context.Context, user, id int64) (wallet.Wallet, error) {
	return s.repo.GetWallet(ctx, user, id)
}

func (s *WalletService) Rename(ctx context.Context, user, id int64, input string) error {
	label, err := wallet.Label(input)
	if err != nil {
		return err
	}
	return s.repo.RenameWallet(ctx, user, id, label)
}

func (s *WalletService) Remove(ctx context.Context, user, id int64) error {
	return s.repo.RemoveWallet(ctx, user, id)
}
