package wallet

import "errors"

var (
	ErrRateLimited   = errors.New("balance request rate limited")
	ErrNoBalanceData = errors.New("account missing from balance response")
)

// Balance amounts are exact decimal strings in display units.
type Balance struct {
	Symbol string
	Amount string
}

// Asset is a fungible token. BaseUnits means decimals were unavailable.
type Asset struct {
	Contract        string
	DisplayContract string
	Symbol          string
	Amount          string
	BaseUnits       bool
	Invalid         bool
	Scam            bool
	NSFW            bool
}

type TokenPage struct {
	Items             []Asset
	More              bool
	Hidden            int
	Pinned            Asset
	PinnedUnavailable bool
}
