package service

import (
	"context"
	"math/big"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// Values are rounded only after multiplication. Total is rounded separately
// from the exact sum. An empty total means there was no usable valuation.
type Valuation struct {
	Values      map[string]string
	Total       string
	Partial     bool
	Unpriced    int
	OldestStale time.Time
}

func (s *BalanceService) value(ctx context.Context, overview *Overview, page wallet.JettonPage) Valuation {
	v := Valuation{Values: make(map[string]string)}
	var assets []string
	amounts := make(map[string]*big.Rat)
	if overview != nil {
		v.Partial = overview.TONErr != nil || overview.JettonErr != nil || page.More
		if overview.TONErr == nil {
			if overview.TON == 0 {
				v.Values[wallet.NativeTON] = "0.00"
			} else {
				assets = append(assets, wallet.NativeTON)
				amounts[wallet.NativeTON] = new(big.Rat).SetFrac(new(big.Int).SetUint64(uint64(overview.TON)), big.NewInt(1_000_000_000))
			}
		}
	}
	add := func(asset, amount string) {
		n, ok := new(big.Rat).SetString(amount)
		if !ok || asset == "" {
			v.Unpriced++
			return
		}
		if amounts[asset] == nil {
			assets = append(assets, asset)
			amounts[asset] = n
		}
	}
	if page.USDT != "" {
		add(wallet.USDTMaster, page.USDT)
	}
	for _, t := range page.Tokens {
		if t.BaseUnits {
			v.Unpriced++
			continue
		}
		add(t.Master, t.Amount)
	}
	var prices map[string]wallet.Quote
	if len(assets) > 0 && s.prices != nil {
		prices = s.prices.Prices(ctx, assets)
	}
	sum := new(big.Rat)
	valued := 0
	for _, asset := range assets {
		q := prices[asset]
		price, ok := q.Price()
		if !ok {
			v.Unpriced++
			continue
		}
		amount := new(big.Rat).Mul(amounts[asset], price)
		sum.Add(sum, amount)
		v.Values[asset] = amount.FloatString(2)
		valued++
		if q.Stale && (v.OldestStale.IsZero() || q.UpdatedAt.Before(v.OldestStale)) {
			v.OldestStale = q.UpdatedAt
		}
	}
	v.Partial = v.Partial || v.Unpriced > 0 || page.USDTUnavailable
	if overview != nil && (valued > 0 || !v.Partial) {
		v.Total = sum.FloatString(2)
	}
	return v
}
