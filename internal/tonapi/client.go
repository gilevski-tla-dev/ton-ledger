// Package tonapi fetches indicative USD prices, never user or wallet balances.
package tonapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/blockchain/ton"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

var errUnavailable = errors.New("TonAPI rates unavailable")

type Client struct {
	http *http.Client
	key  string
	mu   sync.Mutex
	next time.Time
}

func New(key string) *Client {
	return &Client{key: key, http: &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) wait(ctx context.Context) error {
	if c.key != "" {
		return ctx.Err()
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.mu.Lock()
		delay := time.Until(c.next)
		if delay <= 0 {
			c.next = time.Now().Add(4200 * time.Millisecond)
		}
		c.mu.Unlock()
		if delay <= 0 {
			return nil
		}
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

func (c *Client) GetPrices(ctx context.Context, assets []string) (map[string]wallet.Quote, error) {
	if len(assets) == 0 || len(assets) > 100 {
		return nil, errUnavailable
	}
	tokens := make([]string, len(assets))
	requested := make(map[string]bool, len(assets))
	for i, a := range assets {
		requested[a] = true
		if a == wallet.Native {
			tokens[i] = "gram"
		} else {
			raw, err := ton.Normalize(a)
			if err != nil || raw != a {
				return nil, wallet.ErrAddress
			}
			tokens[i] = raw
		}
	}
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	query := url.Values{"tokens": {strings.Join(tokens, ",")}, "currencies": {"usd"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://tonapi.io/v2/rates?"+query.Encode(), nil)
	if err != nil {
		return nil, errUnavailable
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, errUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, wallet.ErrRateLimited
	}
	if res.StatusCode != http.StatusOK {
		return nil, errUnavailable
	}
	const maxBytes = 1 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	var body struct {
		Rates map[string]struct {
			Prices map[string]json.RawMessage `json:"prices"`
		} `json:"rates"`
	}
	if err != nil || len(data) > maxBytes || json.Unmarshal(data, &body) != nil || body.Rates == nil {
		return nil, errUnavailable
	}
	quotes := make(map[string]wallet.Quote)
	for token, rate := range body.Rates {
		asset := wallet.Native
		if !strings.EqualFold(token, "gram") && !strings.EqualFold(token, "ton") {
			asset, err = ton.Normalize(token)
			if err != nil {
				continue
			}
		}
		if !requested[asset] {
			continue
		}
		raw := rate.Prices["USD"]
		if raw == nil {
			raw = rate.Prices["usd"]
		}
		if raw == nil {
			continue
		}
		var n json.Number
		if json.Unmarshal(raw, &n) != nil {
			quotes[asset] = wallet.Quote{}
			continue
		}
		quotes[asset] = wallet.Quote{PriceUSD: n.String()}
	}
	return quotes, nil
}
