package wallet

import (
	"errors"
	"fmt"
	"strings"
)

var (
	ErrRateLimited   = errors.New("balance request rate limited")
	ErrNoBalanceData = errors.New("account missing from balance response")
)

// NanoTON stores the integer amount from the chain without floating-point rounding.
type NanoTON uint64

func (n NanoTON) String() string {
	const unit = 1_000_000_000
	decimal := fmt.Sprintf("%d.%09d", uint64(n)/unit, uint64(n)%unit)
	return strings.TrimRight(strings.TrimRight(decimal, "0"), ".") + " TON"
}

// Jetton amounts are decimal strings because token balances can exceed uint64.
// BaseUnits indicates that the provider did not supply usable decimal metadata.
type Jetton struct {
	Master    string
	Symbol    string
	Amount    string
	BaseUnits bool
	// Missing metadata is distinct from an explicitly invalid master.
	Invalid bool
	Scam    bool
	NSFW    bool
}

type JettonPage struct {
	Tokens          []Jetton
	More            bool
	Hidden          int
	USDT            string
	USDTUnavailable bool
}
