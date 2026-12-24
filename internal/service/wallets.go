// Package service coordinates wallet subscriptions and balance lookups.
package service

import (
	"context"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// WalletRepository scopes every operation to the user. InsertWallet calls
// checkCount with the post-insert count under the user's lock, before commit.
// A duplicate fails before the check. Any check error rolls the insert back.
type WalletRepository interface {
	InsertWallet(ctx context.Context, user int64, network wallet.Network, address string, checkCount func(int64) error) (wallet.Wallet, error)
	ListWallets(ctx context.Context, user int64) ([]wallet.Wallet, error)
	GetWallet(ctx context.Context, user, id int64) (wallet.Wallet, error)
	RenameWallet(ctx context.Context, user, id int64, label string) error
	RemoveWallet(ctx context.Context, user, id int64) error
}

type WalletService struct {
	registry *blockchain.Registry
	repo     WalletRepository
	limit    int
}

func NewWalletService(repo WalletRepository, limit int, registry *blockchain.Registry) *WalletService {
	return &WalletService{repo: repo, limit: limit, registry: registry}
}

func (s *WalletService) Add(ctx context.Context, user int64, network wallet.Network, input string) (wallet.Wallet, error) {
	entry, err := s.registry.Lookup(network)
	if err != nil {
		return wallet.Wallet{}, err
	}
	address, err := entry.Provider.NormalizeAddress(input)
	if err != nil {
		return wallet.Wallet{}, err
	}
	item, err := s.repo.InsertWallet(ctx, user, network, address, func(count int64) error {
		if count > int64(s.limit) {
			return wallet.ErrLimit
		}
		return nil
	})
	if err != nil {
		return wallet.Wallet{}, err
	}
	return s.describe(item), nil
}

func (s *WalletService) Networks() []blockchain.Info { return s.registry.Networks() }

// Keep historical subscriptions visible and removable if an adapter is disabled.
// Balance lookups still require a matching registration.
func (s *WalletService) describe(item wallet.Wallet) wallet.Wallet {
	item.DisplayAddress = item.Address
	item.NetworkName = item.Network.String()
	if entry, err := s.registry.Lookup(item.Network); err == nil {
		item.DisplayAddress = entry.Provider.DisplayAddress(item.Address)
		item.NetworkName = entry.Provider.Info().Name
		if item.Network.Environment != "mainnet" {
			item.NetworkName += " · " + item.Network.Environment
		}
	}
	return item
}

type WalletList struct {
	Items []wallet.Wallet
	Limit int
}

func (l WalletList) CanAdd() bool { return len(l.Items) < l.Limit }

func (s *WalletService) List(ctx context.Context, user int64) (WalletList, error) {
	items, err := s.repo.ListWallets(ctx, user)
	for i := range items {
		items[i] = s.describe(items[i])
	}
	return WalletList{Items: items, Limit: s.limit}, err
}

func (s *WalletService) Get(ctx context.Context, user, id int64) (wallet.Wallet, error) {
	item, err := s.repo.GetWallet(ctx, user, id)
	if err != nil {
		return wallet.Wallet{}, err
	}
	return s.describe(item), nil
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
