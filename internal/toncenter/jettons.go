package toncenter

import (
	"context"
	"encoding/json"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

const usdtMaster = ton.USDTMaster

type jettonResponse struct {
	Wallets []struct {
		Owner   string      `json:"owner"`
		Master  string      `json:"jetton"`
		Balance json.Number `json:"balance"`
	} `json:"jetton_wallets"`
	Metadata map[string]jettonMetadata `json:"metadata"`
}

type jettonMetadata struct {
	Info []struct {
		Type   string `json:"type"`
		Valid  bool   `json:"valid"`
		Scam   bool   `json:"is_scam"`
		NSFW   bool   `json:"is_nsfw"`
		Symbol string `json:"symbol"`
		Extra  struct {
			Decimals json.RawMessage `json:"decimals"`
		} `json:"extra"`
	} `json:"token_info"`
}

func (c *Client) Jettons(ctx context.Context, address string, page, pageSize int) (ton.JettonPage, error) {
	raw, err := ton.Normalize(address)
	if err != nil || page < 0 || pageSize < 1 || pageSize > 100 || page > (1<<31-1)/pageSize {
		return ton.JettonPage{}, wallet.ErrAddress
	}
	return c.jettonQuery(ctx, raw, page, pageSize, false)
}

func (c *Client) USDT(ctx context.Context, address string) (string, error) {
	raw, err := ton.Normalize(address)
	if err != nil {
		return "", err
	}
	result, err := c.jettonQuery(ctx, raw, 0, 1, true)
	return result.USDT, err
}

func (c *Client) jettonQuery(ctx context.Context, owner string, page, pageSize int, onlyUSDT bool) (ton.JettonPage, error) {
	q := url.Values{
		"owner_address":        {owner},
		"exclude_zero_balance": {"true"},
		"limit":                {strconv.Itoa(pageSize + 1)},
		"offset":               {strconv.Itoa(page * pageSize)},
	}
	if onlyUSDT {
		q.Set("jetton_address", usdtMaster)
		q.Set("limit", "1")
	}
	body, err := c.get(ctx, "jetton/wallets", q)
	if err != nil {
		return ton.JettonPage{}, err
	}
	defer body.Close()
	return decodeJettons(body, owner, pageSize, onlyUSDT)
}

func decodeJettons(body io.Reader, owner string, pageSize int, onlyUSDT bool) (ton.JettonPage, error) {
	const maxBytes = 4 << 20
	var result jettonResponse
	b, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil || len(b) > maxBytes || json.Unmarshal(b, &result) != nil {
		return ton.JettonPage{}, errUnavailable
	}
	if result.Wallets == nil || len(result.Wallets) > pageSize+1 || (onlyUSDT && len(result.Wallets) > 1) {
		return ton.JettonPage{}, errUnavailable
	}
	out := ton.JettonPage{More: len(result.Wallets) > pageSize}
	for i, row := range result.Wallets {
		if i == pageSize {
			break
		}
		got, err := ton.Normalize(row.Owner)
		if err != nil || got != owner {
			return ton.JettonPage{}, errUnavailable
		}
		master, err := ton.Normalize(row.Master)
		n := row.Balance.String()
		if err != nil || !digits.MatchString(n) || (onlyUSDT && master != usdtMaster) {
			return ton.JettonPage{}, errUnavailable
		}
		if n == "0" {
			continue
		}
		if master == usdtMaster {
			if out.USDT != "" {
				return ton.JettonPage{}, errUnavailable
			}
			out.USDT = decimal(n, 6)
			continue
		}
		meta, ok := result.Metadata[row.Master]
		if !ok {
			meta = result.Metadata[master]
		}
		out.Tokens = append(out.Tokens, meta.token(master, n))
	}
	return out, nil
}

// Only the master metadata can describe the token. Never trust a wallet's
// symbol as proof of identity or infer a missing decimal scale from it.
func (meta jettonMetadata) token(master, n string) wallet.Asset {
	token := wallet.Asset{Contract: master, Amount: n, BaseUnits: true}

	for _, info := range meta.Info {
		if info.Type != "jetton_masters" {
			continue
		}
		token.Invalid, token.Scam, token.NSFW = !info.Valid, info.Scam, info.NSFW
		if symbol.MatchString(info.Symbol) && !strings.EqualFold(info.Symbol, "USDT") && !strings.EqualFold(info.Symbol, "TON") {
			token.Symbol = info.Symbol
		}
		var d json.Number
		if json.Unmarshal(info.Extra.Decimals, &d) == nil {
			if places, err := strconv.ParseUint(d.String(), 10, 8); err == nil {
				token.Amount = decimal(n, int(places))
				token.BaseUnits = false
			}
		}
		break
	}

	return token
}

var (
	digits = regexp.MustCompile(`^(0|[1-9][0-9]{0,77})$`)
	symbol = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,16}$`)
)

func decimal(n string, places int) string {
	if places == 0 {
		return n
	}
	if len(n) <= places {
		n = strings.Repeat("0", places-len(n)+1) + n
	}
	split := len(n) - places
	return strings.TrimSuffix(strings.TrimRight(n[:split]+"."+n[split:], "0"), ".")
}
