package wallet

import (
	"math/big"
	"regexp"
	"time"
)

// Native is reserved for the chain's own coin. Tokens use canonical contract IDs.
const Native = "native"

// Quote preserves the provider's decimal representation. Missing is only set
// for a confirmed absence in a successful response, never a transport error.
type Quote struct {
	PriceUSD  string    `json:"price_usd"`
	UpdatedAt time.Time `json:"updated_at"`
	Missing   bool      `json:"missing,omitempty"`
	Stale     bool      `json:"-"`
}

// Bound both precision and exponent before allocating arbitrary-precision numbers.
var pricePattern = regexp.MustCompile(`^[0-9]{1,40}(\.[0-9]{1,80})?([eE][+-]?[0-9]{1,2})?$`)

func (q Quote) Price() (*big.Rat, bool) {
	if q.Missing || !pricePattern.MatchString(q.PriceUSD) {
		return nil, false
	}
	p, ok := new(big.Rat).SetString(q.PriceUSD)
	return p, ok && p.Sign() > 0
}
