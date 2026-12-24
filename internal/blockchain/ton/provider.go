package ton

import (
	"context"
	"fmt"
	"strings"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

var Mainnet = wallet.Network{Chain: "ton", Environment: "mainnet"}

// Mainnet master published at https://tether.to/en/supported-protocols/
const USDTMaster = "0:b113a994b5024a16719f69139328eb759596c38a25f59028b146fecdc3621dfe"

type NanoTON uint64

func (n NanoTON) Amount() string {
	const unit = 1_000_000_000
	decimal := fmt.Sprintf("%d.%09d", uint64(n)/unit, uint64(n)%unit)
	return strings.TrimRight(strings.TrimRight(decimal, "0"), ".")
}

type JettonPage struct {
	Tokens []wallet.Asset
	More   bool
	USDT   string
}

type Backend interface {
	Balance(context.Context, string) (NanoTON, error)
	Jettons(ctx context.Context, address string, page, size int) (JettonPage, error)
	USDT(context.Context, string) (string, error)
}

type Provider struct{ client Backend }

func New(client Backend) *Provider { return &Provider{client: client} }

func (*Provider) Info() blockchain.Info {
	return blockchain.Info{ID: Mainnet, Name: "TON", Source: "TON Center", AddressHint: "EQ…, UQ…, raw"}
}

func (*Provider) NormalizeAddress(input string) (string, error) { return Normalize(input) }

func (*Provider) DisplayAddress(raw string) string { return DisplayAddress(raw) }

func (p *Provider) NativeBalance(ctx context.Context, address string) (wallet.Balance, error) {
	n, err := p.client.Balance(ctx, address)
	if err != nil {
		return wallet.Balance{}, err
	}
	return wallet.Balance{Symbol: "TON", Amount: n.Amount()}, nil
}

func usdt(amount string) wallet.Asset {
	if amount == "" {
		return wallet.Asset{}
	}
	return wallet.Asset{Contract: USDTMaster, DisplayContract: DisplayContract(USDTMaster), Symbol: "USDT", Amount: amount}
}

func (p *Provider) PinnedToken(ctx context.Context, address string) (wallet.Asset, error) {
	amount, err := p.client.USDT(ctx, address)
	if err != nil {
		return wallet.Asset{}, err
	}
	return usdt(amount), nil
}

func (p *Provider) Tokens(ctx context.Context, address string, page, size int) (wallet.TokenPage, error) {
	result, err := p.client.Jettons(ctx, address, page, size)
	if err != nil {
		return wallet.TokenPage{}, err
	}
	out := wallet.TokenPage{More: result.More, Pinned: usdt(result.USDT)}
	for _, token := range result.Tokens {
		token.DisplayContract = DisplayContract(token.Contract)
		out.Items = append(out.Items, token)
	}
	return out, nil
}
