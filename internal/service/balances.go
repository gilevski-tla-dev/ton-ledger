package service

import (
	"context"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type BalanceService struct{ wallets *WalletService }

func NewBalanceService(wallets *WalletService) *BalanceService {
	return &BalanceService{wallets: wallets}
}

// Overview keeps independent balance failures. Missing subscriptions and
// disabled networks return a method error before any external requests.
type Overview struct {
	USD       Valuation
	Wallet    wallet.Wallet
	Native    wallet.Balance
	NativeErr error
	Tokens    wallet.TokenPage
	TokenErr  error
	CheckedAt time.Time
}

// AddAndOverview reuses the committed subscription without another database read.
func (s *BalanceService) AddAndOverview(ctx context.Context, user int64, network wallet.Network, input string) (Overview, error) {
	item, err := s.wallets.Add(ctx, user, network, input)
	if err != nil {
		return Overview{}, err
	}
	out, err := s.overview(ctx, item)
	return preview(out), err
}

func (s *BalanceService) Overview(ctx context.Context, user, id int64) (Overview, error) {
	out, err := s.Portfolio(ctx, user, id)
	return preview(out), err
}

// Portfolio returns all visible assets collected within the scan deadline.
// Only the chat preview truncates the result after valuation.
func (s *BalanceService) Portfolio(ctx context.Context, user, id int64) (Overview, error) {
	item, err := s.wallets.Get(ctx, user, id)
	if err != nil {
		return Overview{}, err
	}
	return s.overview(ctx, item)
}

func (s *BalanceService) overview(ctx context.Context, item wallet.Wallet) (Overview, error) {
	entry, err := s.wallets.registry.Lookup(item.Network)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Wallet: item}
	out.Native, out.NativeErr = entry.Provider.NativeBalance(ctx, item.Address)
	out.Tokens, out.TokenErr = portfolio(ctx, entry.Provider, item.Address)
	if out.NativeErr == nil || out.TokenErr == nil {
		out.CheckedAt = time.Now().UTC()
	}
	out.USD = value(ctx, entry.Prices, &out, out.Tokens)
	return out, nil
}

func preview(out Overview) Overview {
	const previewSize = 3
	if len(out.Tokens.Items) > previewSize {
		out.Tokens.Items = out.Tokens.Items[:previewSize]
		out.Tokens.More = true
	}
	return out
}

type TokenPage struct {
	USD      Valuation
	Wallet   wallet.Wallet
	Page     int
	Tokens   wallet.TokenPage
	TokenErr error
}

func (s *BalanceService) Tokens(ctx context.Context, user, id int64, page int) (TokenPage, error) {
	if page < 0 {
		return TokenPage{}, wallet.ErrNotFound
	}
	item, err := s.wallets.Get(ctx, user, id)
	if err != nil {
		return TokenPage{}, err
	}
	entry, err := s.wallets.registry.Lookup(item.Network)
	if err != nil {
		return TokenPage{}, err
	}
	tokens, err := entry.Provider.Tokens(ctx, item.Address, page, 8)
	if err != nil {
		return TokenPage{Wallet: item, Page: page, TokenErr: err}, nil
	}
	if page == 0 && tokens.More && tokens.Pinned.Contract == "" {
		pinToken(ctx, entry.Provider, item.Address, &tokens)
	}
	tokens = filter(tokens)
	return TokenPage{USD: value(ctx, entry.Prices, nil, tokens), Wallet: item, Page: page, Tokens: tokens}, nil
}

func pinToken(ctx context.Context, provider blockchain.BlockchainProvider, address string, page *wallet.TokenPage) {
	if p, ok := provider.(blockchain.PinnedProvider); ok {
		asset, err := p.PinnedToken(ctx, address)
		if err != nil {
			page.PinnedUnavailable = true
			return
		}
		page.Pinned = asset
	}
}

// Fetch the portfolio independently of Telegram's eight-row navigation.
// A failure after the first page leaves a usable, explicitly partial result.
func portfolio(ctx context.Context, provider blockchain.BlockchainProvider, address string) (wallet.TokenPage, error) {
	const size = 100
	deadline := time.Now().Add(4500 * time.Millisecond)
	if end, ok := ctx.Deadline(); ok {
		// Leave time for the first rates request after scanning the portfolio.
		if reserve := end.Add(-1500 * time.Millisecond); reserve.Before(deadline) && time.Until(reserve) > 0 {
			deadline = reserve
		}
	}
	scan, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	var all wallet.TokenPage
	seen := make(map[string]bool)
	for page := 0; ; page++ {
		part, err := provider.Tokens(scan, address, page, size)
		if err != nil {
			if page == 0 {
				return wallet.TokenPage{}, err
			}
			break
		}
		if all.Pinned.Contract == "" {
			all.Pinned = part.Pinned
		}
		before := len(seen)
		for _, token := range part.Items {
			if seen[token.Contract] {
				continue
			}
			seen[token.Contract] = true
			all.Items = append(all.Items, token)
		}
		all.More = part.More
		if !part.More || scan.Err() != nil || (page > 0 && len(seen) == before) {
			break
		}
	}
	if all.More && all.Pinned.Contract == "" {
		pinToken(scan, provider, address, &all)
	}
	return filter(all), nil
}

func hidden(token wallet.Asset) bool {
	return token.Contract == "" || token.Contract == wallet.Native || token.Invalid || token.Scam || token.NSFW
}

func filter(result wallet.TokenPage) wallet.TokenPage {
	if result.Pinned.Contract != "" && hidden(result.Pinned) {
		result.Pinned = wallet.Asset{}
		result.Hidden++
	}
	// Keep the provider's page boundaries and never modify a cached slice.
	visible := make([]wallet.Asset, 0, len(result.Items))
	for _, token := range result.Items {
		if token.Contract == result.Pinned.Contract && token.Contract != "" {
			continue
		}
		if hidden(token) {
			result.Hidden++
			continue
		}
		if token.DisplayContract == "" {
			token.DisplayContract = token.Contract
		}
		visible = append(visible, token)
	}
	result.Items = visible
	return result
}
