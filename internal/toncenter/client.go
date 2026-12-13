// Package toncenter reads mainnet account balances from TON Center API v3.
package toncenter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

const endpoint = "https://toncenter.com/api/v3/accountStates"

var errUnavailable = errors.New("TON Center balance unavailable")

type Client struct {
	http              *http.Client
	key               string
	mu                sync.Mutex
	nextPublicRequest time.Time
}

func New(apiKey string) *Client {
	return &Client{
		key: apiKey,
		http: &http.Client{
			Timeout: 3 * time.Second,
			// A redirect must never forward X-API-Key to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Anonymous requests share a one-request-per-second allowance across chats.
func (c *Client) allow() bool {
	if c.key != "" {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if now.Before(c.nextPublicRequest) {
		return false
	}
	c.nextPublicRequest = now.Add(time.Second)
	return true
}

func (c *Client) Balance(ctx context.Context, address string) (wallet.NanoTON, error) {
	raw, err := wallet.Normalize(address)
	if err != nil {
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if !c.allow() {
		return 0, wallet.ErrRateLimited
	}
	query := url.Values{"address": {raw}, "include_boc": {"false"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return 0, errUnavailable
	}
	if c.key != "" {
		req.Header.Set("X-API-Key", c.key)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		// Transport errors can include the full request URL.
		return 0, errUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return 0, wallet.ErrRateLimited
	}
	if res.StatusCode != http.StatusOK {
		return 0, errUnavailable
	}
	return decodeBalance(res.Body, raw)
}

func decodeBalance(r io.Reader, raw string) (wallet.NanoTON, error) {
	const maxBody = 256 << 10
	data, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil || len(data) > maxBody {
		return 0, errUnavailable
	}
	var result struct {
		Accounts []struct {
			Address string      `json:"address"`
			Balance json.Number `json:"balance"`
		} `json:"accounts"`
	}
	if json.Unmarshal(data, &result) != nil || result.Accounts == nil {
		return 0, errUnavailable
	}
	if len(result.Accounts) == 0 {
		return 0, wallet.ErrNoBalanceData
	}
	if len(result.Accounts) != 1 {
		return 0, errUnavailable
	}
	account := result.Accounts[0]
	got, err := wallet.Normalize(account.Address)
	if err != nil || got != raw {
		return 0, errUnavailable
	}
	n, err := strconv.ParseUint(account.Balance.String(), 10, 64)
	if err != nil {
		return 0, errUnavailable
	}
	return wallet.NanoTON(n), nil
}
