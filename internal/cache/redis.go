// Package cache stores public USD quotes. No wallet or user data is cached.
package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type Redis struct {
	client        *redis.Client
	prefix        string
	fresh, maxAge time.Duration
}

func NewRedis(addr, password string, db int, fresh, maxAge time.Duration) *Redis {
	client := redis.NewClient(&redis.Options{
		Addr: addr, Password: password, DB: db, MaxRetries: -1, DialerRetries: 1,
		DialTimeout: 100 * time.Millisecond, ReadTimeout: 100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond, ContextTimeoutEnabled: true,
	})
	return &Redis{client: client, prefix: "price:v1:usd:", fresh: fresh, maxAge: maxAge}
}

func (r *Redis) Close() error { return r.client.Close() }

func (r *Redis) GetMany(ctx context.Context, assets []string) (map[string]wallet.Quote, error) {
	out := make(map[string]wallet.Quote)
	if len(assets) == 0 {
		return out, nil
	}
	keys := make([]string, len(assets))
	for i, a := range assets {
		keys[i] = r.prefix + a
	}
	rows, err := r.client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		value, ok := row.(string)
		if !ok || len(value) > 512 {
			continue
		}
		var q wallet.Quote
		if json.Unmarshal([]byte(value), &q) != nil || q.UpdatedAt.IsZero() || q.UpdatedAt.After(time.Now()) {
			continue
		}
		if _, valid := q.Price(); valid || (q.Missing && q.PriceUSD == "") {
			out[assets[i]] = q
		}
	}
	return out, nil
}

func (r *Redis) SetMany(ctx context.Context, quotes map[string]wallet.Quote) error {
	_, err := r.client.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for asset, q := range quotes {
			ttl := r.maxAge
			if q.Missing {
				ttl = r.fresh
			}
			remaining := time.Until(q.UpdatedAt.Add(ttl))
			if remaining < time.Millisecond {
				continue
			}
			data, err := json.Marshal(q)
			if err != nil {
				return err
			}
			pipe.Set(ctx, r.prefix+asset, data, remaining)
		}
		return nil
	})
	return err
}
