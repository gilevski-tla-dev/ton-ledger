package blockchain

import (
	"context"
	"strings"
	"testing"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type stubProvider struct {
	BlockchainProvider
	id wallet.Network
}

func (s stubProvider) Info() Info { return Info{ID: s.id, Name: "Example", Source: "Explorer"} }

type stubPrices struct{ id wallet.Network }

func (s stubPrices) Network() wallet.Network                                { return s.id }
func (stubPrices) Prices(context.Context, []string) map[string]wallet.Quote { return nil }

func TestRegistry(t *testing.T) {
	mainnet := wallet.Network{Chain: "example", Environment: "mainnet"}
	testnet := wallet.Network{Chain: "example", Environment: "testnet"}
	main := Entry{Provider: stubProvider{id: mainnet}}
	test := Entry{Provider: stubProvider{id: testnet}, Prices: stubPrices{id: testnet}}
	for name, entries := range map[string][]Entry{
		"empty":               nil,
		"nil provider":        {{}},
		"duplicate":           {main, main},
		"invalid chain":       {{Provider: stubProvider{id: wallet.Network{Chain: "bad:chain", Environment: "mainnet"}}}},
		"missing environment": {{Provider: stubProvider{id: wallet.Network{Chain: "example"}}}},
		"long environment":    {{Provider: stubProvider{id: wallet.Network{Chain: "example", Environment: strings.Repeat("x", 25)}}}},
		"wrong price network": {{Provider: main.Provider, Prices: test.Prices}},
	} {
		if _, err := NewRegistry(entries...); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	registry, err := NewRegistry(test, main)
	if err != nil {
		t.Fatal(err)
	}
	networks := registry.Networks()
	if len(networks) != 2 || networks[0].ID != testnet || networks[1].ID != mainnet {
		t.Fatal(networks)
	}
	networks[0].ID = mainnet
	if registry.Networks()[0].ID != testnet {
		t.Fatal("caller mutated registry")
	}
	if _, err := registry.Lookup(wallet.Network{}); err != wallet.ErrNetwork {
		t.Fatal(err)
	}
	if entry, err := registry.Lookup(mainnet); err != nil || entry.Prices != nil {
		t.Fatal("expected balance-only adapter")
	}
}
