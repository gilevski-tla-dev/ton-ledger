// Package blockchain routes watch-only operations to registered network adapters.
package blockchain

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// Info supplies the network picker and the address disclosure without exposing
// credentials or provider-specific response types to the Telegram layer.
type Info struct {
	ID          wallet.Network
	Name        string
	Source      string
	AddressHint string
}

// BlockchainProvider returns decimal amounts in display units. Contract IDs
// are canonical, nonempty and distinct from wallet.Native.
type BlockchainProvider interface {
	Info() Info
	NormalizeAddress(string) (string, error)
	DisplayAddress(string) string
	NativeBalance(context.Context, string) (wallet.Balance, error)
	Tokens(ctx context.Context, address string, page, size int) (wallet.TokenPage, error)
}

// PinnedProvider is optional. Only used if the first page may omit a
// featured token and the full portfolio was not fetched.
type PinnedProvider interface {
	PinnedToken(context.Context, string) (wallet.Asset, error)
}

type PriceSource interface {
	Network() wallet.Network
	Prices(context.Context, []string) map[string]wallet.Quote
}

type Entry struct {
	Provider BlockchainProvider
	Prices   PriceSource // nil for a network without USD quotes
}

// Registry is immutable after startup. Registration order is menu order.
type Registry struct {
	entries  map[wallet.Network]Entry
	networks []Info
}

// Two bounded identifiers also fit in Telegram's 64-byte callback payload.
var identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,23}$`)

func NewRegistry(entries ...Entry) (*Registry, error) {
	if len(entries) == 0 {
		return nil, fmt.Errorf("no blockchain providers")
	}
	r := &Registry{entries: make(map[wallet.Network]Entry)}
	for _, entry := range entries {
		if entry.Provider == nil {
			return nil, fmt.Errorf("missing blockchain provider")
		}
		info := entry.Provider.Info()
		id := info.ID
		if !identifier.MatchString(id.Chain) || !identifier.MatchString(id.Environment) || strings.TrimSpace(info.Name) == "" || strings.TrimSpace(info.Source) == "" {
			return nil, fmt.Errorf("invalid network metadata for %s", id)
		}
		if _, ok := r.entries[id]; ok {
			return nil, fmt.Errorf("duplicate network %s", id)
		}
		if entry.Prices != nil && entry.Prices.Network() != id {
			return nil, fmt.Errorf("price provider mismatch for %s", id)
		}
		r.entries[id] = entry
		r.networks = append(r.networks, info)
	}
	return r, nil
}

func (r *Registry) Networks() []Info { return slices.Clone(r.networks) }

func (r *Registry) Lookup(id wallet.Network) (Entry, error) {
	entry, ok := r.entries[id]
	if !ok {
		return Entry{}, wallet.ErrNetwork
	}
	return entry, nil
}
