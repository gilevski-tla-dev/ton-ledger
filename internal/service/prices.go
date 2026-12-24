package service

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// PriceProvider omits unknown assets on success. A failed request must not
// turn a temporary outage into a cached negative lookup.
type PriceProvider interface {
	GetPrices(context.Context, []string) (map[string]wallet.Quote, error)
}

type PriceCache interface {
	GetMany(context.Context, []string) (map[string]wallet.Quote, error)
	SetMany(context.Context, map[string]wallet.Quote) error
}

type PriceService struct {
	network       wallet.Network
	provider      PriceProvider
	cache         PriceCache
	fresh, maxAge time.Duration
	mu            sync.Mutex
	pending       map[string]*lookup
}

type lookup struct {
	done  chan struct{}
	quote wallet.Quote
}

func NewPriceService(network wallet.Network, provider PriceProvider, cache PriceCache, fresh, maxAge time.Duration) *PriceService {
	return &PriceService{network: network, provider: provider, cache: cache, fresh: fresh, maxAge: maxAge, pending: make(map[string]*lookup)}
}

func (s *PriceService) Network() wallet.Network { return s.network }

// Pending requests are local to one network. Both cache tiers are shared.
func (s *PriceService) cacheKey(asset string) string {
	return s.network.String() + ":usd:" + asset
}

// Prices shares work by asset even when concurrent wallets only partially
// overlap. Each caller waits on its own context. No lock is held during I/O.
func (s *PriceService) Prices(ctx context.Context, assets []string) map[string]wallet.Quote {
	calls := make(map[string]*lookup, len(assets))
	var owned []string
	s.mu.Lock()
	for _, a := range assets {
		if s.pending[a] == nil {
			s.pending[a] = &lookup{done: make(chan struct{})}
			owned = append(owned, a)
		}
		calls[a] = s.pending[a]
	}
	s.mu.Unlock()

	if len(owned) > 0 {
		s.resolve(ctx, owned)
	}

	result := make(map[string]wallet.Quote)
	for asset, call := range calls {
		select {
		case <-call.done:
		case <-ctx.Done():
			// Retain already completed results when a later batch timed out.
			select {
			case <-call.done:
			default:
				continue
			}
		}
		q := call.quote
		age := time.Since(q.UpdatedAt)
		if _, ok := q.Price(); ok && age >= 0 && age < s.maxAge {
			q.Stale = age >= s.fresh
			result[asset] = q
		}
	}
	return result
}

// Release hits immediately so a large wallet cannot keep unrelated chats
// waiting for its remaining price batches.
func (s *PriceService) publish(assets []string, values map[string]wallet.Quote) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range assets {
		call := s.pending[a]
		call.quote = values[a]
		delete(s.pending, a)
		close(call.done)
	}
}

func (s *PriceService) resolve(ctx context.Context, assets []string) {
	keys := make([]string, len(assets))
	for i, a := range assets {
		keys[i] = s.cacheKey(a)
	}
	rows, _ := s.cache.GetMany(ctx, keys)
	cached := make(map[string]wallet.Quote, len(assets))
	for i, a := range assets {
		cached[a] = rows[keys[i]]
	}
	var ready, needed []string
	for _, a := range assets {
		q := cached[a]
		age := time.Since(q.UpdatedAt)
		_, valid := q.Price()
		if age >= 0 && age < s.fresh && (valid || q.Missing) {
			ready = append(ready, a)
		} else {
			needed = append(needed, a)
		}
	}
	s.publish(ready, cached)
	for batch := range slices.Chunk(needed, 100) {
		if ctx.Err() != nil {
			s.publish(batch, cached)
			continue
		}
		prices, err := s.provider.GetPrices(ctx, batch)
		if err != nil {
			s.publish(batch, cached)
			continue
		}
		s.publish(batch, s.update(ctx, batch, prices, cached))
	}
}

func (s *PriceService) update(ctx context.Context, needed []string, prices, cached map[string]wallet.Quote) map[string]wallet.Quote {
	out := make(map[string]wallet.Quote, len(needed))
	now := time.Now().UTC()
	updates := make(map[string]wallet.Quote)
	for _, a := range needed {
		q, found := prices[a]
		if !found {
			q = wallet.Quote{Missing: true}
		} else if _, ok := q.Price(); !ok {
			// Preserve an eligible stale quote on malformed data.
			out[a] = cached[a]
			continue
		}
		q.UpdatedAt = now
		updates[s.cacheKey(a)] = q
		out[a] = q
	}
	if len(updates) > 0 {
		_ = s.cache.SetMany(ctx, updates)
	}
	return out
}
