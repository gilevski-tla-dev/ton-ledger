package service

import (
	"context"
	"strings"
	"testing"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

const friendly = "UQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAJKZ"

// One user and one slot suffice to exercise the repository contract.
type testRepo struct {
	item                    wallet.Wallet
	inserts, renames, reads int
}

func (r *testRepo) InsertWallet(_ context.Context, user int64, network wallet.Network, address string, checkCount func(int64) error) (wallet.Wallet, error) {
	r.inserts++
	if user != 42 {
		return wallet.Wallet{}, wallet.ErrNotFound
	}
	count := int64(1)
	if r.item.ID != 0 {
		if network == r.item.Network && address == r.item.Address {
			return wallet.Wallet{}, wallet.ErrDuplicate
		}
		count++
	}
	if err := checkCount(count); err != nil {
		return wallet.Wallet{}, err
	}
	r.item = wallet.Wallet{ID: 7, Network: network, Address: address}
	return r.item, nil
}

func (r *testRepo) ListWallets(_ context.Context, user int64) ([]wallet.Wallet, error) {
	if user == 42 && r.item.ID != 0 {
		return []wallet.Wallet{r.item}, nil
	}
	return nil, nil
}

func (r *testRepo) GetWallet(_ context.Context, user, id int64) (wallet.Wallet, error) {
	r.reads++
	if user != 42 || id != r.item.ID || id == 0 {
		return wallet.Wallet{}, wallet.ErrNotFound
	}
	return r.item, nil
}

func (r *testRepo) RenameWallet(ctx context.Context, user, id int64, label string) error {
	r.renames++
	if _, err := r.GetWallet(ctx, user, id); err != nil {
		return err
	}
	r.item.Label = label
	return nil
}

func (r *testRepo) RemoveWallet(ctx context.Context, user, id int64) error {
	if _, err := r.GetWallet(ctx, user, id); err != nil {
		return err
	}
	r.item = wallet.Wallet{}
	return nil
}

func TestWalletLifecycle(t *testing.T) {
	ctx := t.Context()
	repo := &testRepo{}
	s := NewWalletService(repo, 1, testRegistry(t, &testProvider{}, nil))
	if _, err := s.Add(ctx, 42, ton.Mainnet, "bad input"); err != wallet.ErrAddress || repo.inserts != 0 {
		t.Fatalf("invalid address reached storage or wrong error: %v", err)
	}
	item, err := s.Add(ctx, 42, ton.Mainnet, " "+friendly+" ")
	if err != nil || item.Address != "0:"+strings.Repeat("0", 64) {
		t.Fatalf("normalized address: %+v, %v", item, err)
	}
	if _, err := s.Add(ctx, 42, ton.Mainnet, item.Address); err != wallet.ErrDuplicate {
		t.Fatalf("duplicate at limit: %v", err)
	}
	if _, err := s.Add(ctx, 42, ton.Mainnet, "0:"+strings.Repeat("a", 64)); err != wallet.ErrLimit {
		t.Fatalf("over limit: %v", err)
	}
	if err := s.Rename(ctx, 42, item.ID, "bad\nname"); err != wallet.ErrLabel || repo.renames != 0 {
		t.Fatalf("invalid label reached storage or wrong error: %v", err)
	}
	if err := s.Rename(ctx, 42, item.ID, "  Биржа "); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, 42)
	if err != nil || list.CanAdd() || list.Limit != 1 || len(list.Items) != 1 || list.Items[0].Label != "Биржа" {
		t.Fatalf("wallet list: %+v, %v", list, err)
	}
	if err := s.Remove(ctx, 43, item.ID); err != wallet.ErrNotFound {
		t.Fatalf("foreign removal: %v", err)
	}
	if err := s.Remove(ctx, 42, item.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := s.List(ctx, 42); err != nil || !list.CanAdd() || len(list.Items) != 0 {
		t.Fatalf("after removal: %+v, %v", list, err)
	}
}

func testRegistry(t *testing.T, provider ton.Backend, prices blockchain.PriceSource) *blockchain.Registry {
	t.Helper()
	r, err := blockchain.NewRegistry(blockchain.Entry{Provider: ton.New(provider), Prices: prices})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
