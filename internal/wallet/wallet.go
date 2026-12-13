// Package wallet validates mainnet addresses and describes watch-only subscriptions.
package wallet

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrAddress   = errors.New("invalid TON mainnet address")
	ErrLabel     = errors.New("invalid wallet label")
	ErrDuplicate = errors.New("wallet already added")
	ErrLimit     = errors.New("wallet limit reached")
	ErrNotFound  = errors.New("wallet not found")
)

const (
	bounceable    byte = 0x11
	nonBounceable byte = 0x51
)

type Wallet struct {
	ID      int64  // Subscription ID, never the shared address ID.
	Address string // Canonical raw address used for storage and duplicate checks.
	Label   string
}

type Store interface {
	AddWallet(ctx context.Context, user int64, address string, limit int) (Wallet, error)
	ListWallets(ctx context.Context, user int64) ([]Wallet, error)
	GetWallet(ctx context.Context, user, id int64) (Wallet, error)
	RenameWallet(ctx context.Context, user, id int64, label string) error
	RemoveWallet(ctx context.Context, user, id int64) error
}

// Normalize converts raw and user-friendly addresses to the same raw key.
// https://docs.ton.org/foundations/addresses/formats
func Normalize(input string) (string, error) {
	s := strings.TrimSpace(input)
	if wc, hash, ok := strings.Cut(s, ":"); ok {
		if _, err := rawAccount(wc, hash); err != nil {
			return "", ErrAddress
		}
		return wc + ":" + strings.ToLower(hash), nil
	}
	if len(s) != 48 {
		return "", ErrAddress
	}
	data, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(s)
	}
	// Accept bounceable and non-bounceable tags without the test-only bit.
	if err != nil || len(data) != 36 || (data[0] != bounceable && data[0] != nonBounceable) || crc16(data[:34]) != binary.BigEndian.Uint16(data[34:]) {
		return "", ErrAddress
	}
	switch data[1] {
	case 0:
		return "0:" + hex.EncodeToString(data[2:34]), nil
	case 0xff:
		return "-1:" + hex.EncodeToString(data[2:34]), nil
	default:
		return "", ErrAddress
	}
}

func rawAccount(wc, hash string) ([]byte, error) {
	if (wc != "0" && wc != "-1") || len(hash) != 64 {
		return nil, ErrAddress
	}
	return hex.DecodeString(hash)
}

// DisplayAddress encodes a stored address in the URL-safe, non-bounceable
// mainnet format. The original bounce flag is not part of the stored key.
func (w Wallet) DisplayAddress() string {
	return friendlyAddress(w.Address, nonBounceable)
}

// DisplayMasterAddress renders the jetton contract in bounceable form.
func (j Jetton) DisplayMasterAddress() string {
	return friendlyAddress(j.Master, bounceable)
}

func friendlyAddress(raw string, tag byte) string {
	wc, hash, _ := strings.Cut(raw, ":")
	account, err := rawAccount(wc, hash)
	if err != nil {
		return "—"
	}
	var data [36]byte
	data[0] = tag
	if wc == "-1" {
		data[1] = 0xff
	}
	copy(data[2:34], account)
	binary.BigEndian.PutUint16(data[34:], crc16(data[:34]))
	return base64.RawURLEncoding.EncodeToString(data[:])
}

// CRC-16/XMODEM, polynomial 0x1021 and initial value zero.
func crc16(data []byte) uint16 {
	var sum uint16
	for _, b := range data {
		sum ^= uint16(b) << 8
		for range 8 {
			if sum&0x8000 != 0 {
				sum = sum<<1 ^ 0x1021
			} else {
				sum <<= 1
			}
		}
	}
	return sum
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
