package service

import (
	"context"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// BalanceProvider receives only public addresses from verified subscriptions.
type BalanceProvider interface {
	Balance(ctx context.Context, address string) (wallet.NanoTON, error)
	Jettons(ctx context.Context, address string, page, pageSize int) (wallet.JettonPage, error)
	USDT(ctx context.Context, address string) (string, error)
}

type PriceSource interface {
	Prices(context.Context, []string) map[string]wallet.Quote
}

type BalanceService struct {
	prices   PriceSource
	wallets  *WalletService
	provider BalanceProvider
}

func NewBalanceService(wallets *WalletService, provider BalanceProvider, prices PriceSource) *BalanceService {
	return &BalanceService{wallets: wallets, provider: provider, prices: prices}
}

// Provider failures are independent. The method error is reserved for a
// subscription failure, which must prevent all external requests.
type Overview struct {
	USD       Valuation
	Wallet    wallet.Wallet
	TON       wallet.NanoTON
	TONErr    error
	Jettons   wallet.JettonPage
	JettonErr error
	CheckedAt time.Time
}

// AddAndOverview reuses the committed subscription without another database read.
func (s *BalanceService) AddAndOverview(ctx context.Context, user int64, input string) (Overview, error) {
	item, err := s.wallets.Add(ctx, user, input)
	if err != nil {
		return Overview{}, err
	}
	return s.overview(ctx, item), nil
}

func (s *BalanceService) Overview(ctx context.Context, user, id int64) (Overview, error) {
	item, err := s.wallets.Get(ctx, user, id)
	if err != nil {
		return Overview{}, err
	}
	return s.overview(ctx, item), nil
}

func (s *BalanceService) overview(ctx context.Context, item wallet.Wallet) Overview {
	const previewSize = 3
	out := Overview{Wallet: item}
	out.TON, out.TONErr = s.provider.Balance(ctx, item.Address)
	out.Jettons, out.JettonErr = s.portfolio(ctx, item.Address)
	if out.TONErr == nil || out.JettonErr == nil {
		out.CheckedAt = time.Now().UTC()
	}
	out.USD = s.value(ctx, &out, out.Jettons)
	if len(out.Jettons.Tokens) > previewSize {
		out.Jettons.Tokens = out.Jettons.Tokens[:previewSize]
		out.Jettons.More = true
	}
	return out
}

type TokenPage struct {
	USD       Valuation
	Wallet    wallet.Wallet
	Page      int
	Jettons   wallet.JettonPage
	JettonErr error
}

func (s *BalanceService) Tokens(ctx context.Context, user, id int64, page int) (TokenPage, error) {
	if page < 0 {
		return TokenPage{}, wallet.ErrNotFound
	}
	item, err := s.wallets.Get(ctx, user, id)
	if err != nil {
		return TokenPage{}, err
	}
	tokens, err := s.provider.Jettons(ctx, item.Address, page, 8)
	if err == nil {
		if page == 0 && tokens.More && tokens.USDT == "" {
			s.pinUSDT(ctx, item.Address, &tokens)
		}
		tokens = filter(tokens)
	}
	return TokenPage{USD: s.value(ctx, nil, tokens), Wallet: item, Page: page, Jettons: tokens, JettonErr: err}, nil
}

func (s *BalanceService) pinUSDT(ctx context.Context, address string, page *wallet.JettonPage) {
	usd, err := s.provider.USDT(ctx, address)
	if err != nil {
		page.USDTUnavailable = true
		return
	}
	page.USDT = usd
}

// Fetch the portfolio independently of Telegram's eight-row navigation.
// A failure after the first page leaves a usable, explicitly partial result.
func (s *BalanceService) portfolio(ctx context.Context, address string) (wallet.JettonPage, error) {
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
	var all wallet.JettonPage
	seen := make(map[string]bool)
	for page := 0; ; page++ {
		part, err := s.provider.Jettons(scan, address, page, size)
		if err != nil {
			if page == 0 {
				return wallet.JettonPage{}, err
			}
			break
		}
		if all.USDT == "" {
			all.USDT = part.USDT
		}
		before := len(seen)
		for _, token := range part.Tokens {
			if seen[token.Master] {
				continue
			}
			seen[token.Master] = true
			all.Tokens = append(all.Tokens, token)
		}
		all.More = part.More
		if !part.More || scan.Err() != nil || (page > 0 && len(seen) == before) {
			break
		}
	}
	if all.More && all.USDT == "" {
		s.pinUSDT(scan, address, &all)
	}
	return filter(all), nil
}

func filter(result wallet.JettonPage) wallet.JettonPage {
	// Keep the provider's page boundaries and never modify a cached slice.
	visible := make([]wallet.Jetton, 0, len(result.Tokens))
	for _, token := range result.Tokens {
		if token.Invalid || token.Scam || token.NSFW {
			result.Hidden++
			continue
		}
		visible = append(visible, token)
	}
	result.Tokens = visible
	return result
}
