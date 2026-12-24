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

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

const endpoint = "https://toncenter.com/api/v3/"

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
// Wait for the next slot so a wallet's second lookup can follow its first.
func (c *Client) wait(ctx context.Context) error {
	if c.key != "" {
		return ctx.Err()
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		delay := time.Until(c.nextPublicRequest)
		if delay <= 0 {
			c.nextPublicRequest = time.Now().Add(time.Second)
			c.mu.Unlock()
			return nil
		}
		c.mu.Unlock()
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= delay {
			return wallet.ErrRateLimited
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

func (c *Client) Balance(ctx context.Context, address string) (ton.NanoTON, error) {
	raw, err := ton.Normalize(address)
	if err != nil {
		return 0, err
	}
	query := url.Values{"address": {raw}, "include_boc": {"false"}}
	body, err := c.get(ctx, "accountStates", query)
	if err != nil {
		return 0, err
	}
	defer body.Close()
	return decodeBalance(body, raw)
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (io.ReadCloser, error) {
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+path+"?"+query.Encode(), nil)
	if err != nil {
		return nil, errUnavailable
	}
	if c.key != "" {
		req.Header.Set("X-API-Key", c.key)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Transport errors can include the full request URL.
		return nil, errUnavailable
	}
	if res.StatusCode == http.StatusOK {
		return res.Body, nil
	}
	res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, wallet.ErrRateLimited
	}
	return nil, errUnavailable
}

func decodeBalance(r io.Reader, raw string) (ton.NanoTON, error) {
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
	got, err := ton.Normalize(account.Address)
	if err != nil || got != raw {
		return 0, errUnavailable
	}
	n, err := strconv.ParseUint(account.Balance.String(), 10, 64)
	if err != nil {
		return 0, errUnavailable
	}
	return ton.NanoTON(n), nil
}
