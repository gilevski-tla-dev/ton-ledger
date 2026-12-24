package cache

import (
	"container/list"
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type Store interface {
	GetMany(context.Context, []string) (map[string]wallet.Quote, error)
	SetMany(context.Context, map[string]wallet.Quote) error
}

// Fallback keeps a bounded local copy, including quotes read from other
// processes. PriceService enforces the same age limits on both stores.
type Fallback struct {
	primary Store
	mu      sync.Mutex
	retryAt time.Time
	recent  list.List
	entries map[string]*list.Element
}

type entry struct {
	asset string
	quote wallet.Quote
}

func NewFallback(primary Store) *Fallback {
	return &Fallback{primary: primary, entries: make(map[string]*list.Element)}
}

func (f *Fallback) available() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.primary != nil && !time.Now().Before(f.retryAt)
}

func (f *Fallback) failed(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Now().Before(f.retryAt) {
		return
	}
	f.retryAt = time.Now().Add(30 * time.Second)
	slog.Warn("Redis unavailable, using local price cache for 30 seconds")
}

// Caller holds mu. Never let a slower read overwrite a newer local quote.
func (f *Fallback) remember(asset string, q wallet.Quote) {
	if e := f.entries[asset]; e != nil {
		if e.Value.(entry).quote.UpdatedAt.Before(q.UpdatedAt) {
			e.Value = entry{asset, q}
		}
		f.recent.MoveToFront(e)
		return
	}
	if f.recent.Len() >= 4096 {
		oldest := f.recent.Remove(f.recent.Back()).(entry)
		delete(f.entries, oldest.asset)
	}
	f.entries[asset] = f.recent.PushFront(entry{asset, q})
}

func (f *Fallback) GetMany(ctx context.Context, assets []string) (map[string]wallet.Quote, error) {
	var remote map[string]wallet.Quote
	if f.available() {
		read, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		var err error
		remote, err = f.primary.GetMany(read, assets)
		cancel()
		if err != nil {
			f.failed(ctx)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]wallet.Quote, len(assets))
	for _, a := range assets {
		if q, ok := remote[a]; ok {
			f.remember(a, q)
		}
		if e := f.entries[a]; e != nil {
			f.recent.MoveToFront(e)
			out[a] = e.Value.(entry).quote
		}
	}
	return out, nil
}

func (f *Fallback) SetMany(ctx context.Context, quotes map[string]wallet.Quote) error {
	f.mu.Lock()
	for a, q := range quotes {
		f.remember(a, q)
	}
	f.mu.Unlock()
	if f.available() {
		write, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		defer cancel()
		if err := f.primary.SetMany(write, quotes); err != nil {
			f.failed(ctx)
		}
	}
	return nil
}
