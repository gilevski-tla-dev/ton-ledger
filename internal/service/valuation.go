package service

import (
	"context"
	"math/big"
	"regexp"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// Accept bounded, unsigned decimal amounts from adapters.
var amountPattern = regexp.MustCompile(`^[0-9]{1,256}(\.[0-9]{1,256})?$`)

// Values are rounded only after multiplication. Total is rounded separately
// from the exact sum. An empty total means there was no usable valuation.
type Valuation struct {
	Values      map[string]string
	Total       string
	Partial     bool
	Unpriced    int
	OldestStale time.Time
}

func value(ctx context.Context, source blockchain.PriceSource, overview *Overview, page wallet.TokenPage) Valuation {
	v := Valuation{Values: make(map[string]string)}
	var assets []string
	amounts := make(map[string]*big.Rat)
	add := func(asset, amount string) {
		if asset == "" || !amountPattern.MatchString(amount) {
			v.Unpriced++
			return
		}
		n, _ := new(big.Rat).SetString(amount)
		if n.Sign() == 0 {
			v.Values[asset] = "0.00"
			return
		}
		if amounts[asset] == nil {
			assets = append(assets, asset)
			amounts[asset] = n
		}
	}
	if overview != nil {
		v.Partial = overview.NativeErr != nil || overview.TokenErr != nil || page.More
		if overview.NativeErr == nil {
			add(wallet.Native, overview.Native.Amount)
		}
	}
	if t := page.Pinned; t.Contract != "" {
		if t.BaseUnits {
			v.Unpriced++
		} else {
			add(t.Contract, t.Amount)
		}
	}
	for _, t := range page.Items {
		if t.BaseUnits {
			v.Unpriced++
			continue
		}
		add(t.Contract, t.Amount)
	}
	var prices map[string]wallet.Quote
	if len(assets) > 0 && source != nil {
		prices = source.Prices(ctx, assets)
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
	v.Partial = v.Partial || v.Unpriced > 0 || page.PinnedUnavailable
	if overview != nil && (valued > 0 || !v.Partial) {
		v.Total = sum.FloatString(2)
	}
	return v
}
