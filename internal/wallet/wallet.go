// Package wallet defines network-independent watch-only subscriptions.
package wallet

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrNetwork   = errors.New("unsupported blockchain network")
	ErrAddress   = errors.New("invalid public address")
	ErrLabel     = errors.New("invalid wallet label")
	ErrDuplicate = errors.New("wallet already added")
	ErrLimit     = errors.New("wallet limit reached")
	ErrNotFound  = errors.New("wallet not found")
)

// Network is the full routing and persistence key, including the environment.
type Network struct {
	Chain       string
	Environment string
}

func (n Network) String() string { return n.Chain + ":" + n.Environment }

type Wallet struct {
	ID      int64
	Network Network
	Address string // Canonical key supplied by the registered adapter.
	Label   string
	// Derived by WalletService, never persisted.
	NetworkName    string
	DisplayAddress string
}

func Label(input string) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 40 {
		return "", ErrLabel
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return "", ErrLabel
		}
	}
	return s, nil
}
