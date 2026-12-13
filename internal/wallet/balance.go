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
