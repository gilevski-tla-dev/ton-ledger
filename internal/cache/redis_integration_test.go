//go:build integration

package cache

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/config"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

func TestRedisPriceCache(t *testing.T) {
	t.Chdir("../..")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	r := NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, time.Minute, 5*time.Minute)
	defer r.Close()
	r.prefix = "price:test:" + rand.Text() + ":"
	now := time.Now().UTC()
	quotes := map[string]wallet.Quote{
		"ton":     {PriceUSD: "3.0000091222113221", UpdatedAt: now.Add(-time.Minute)},
		"unknown": {Missing: true, UpdatedAt: now},
	}
	defer r.client.Del(ctx, r.prefix+"ton", r.prefix+"unknown")
	if err := r.SetMany(ctx, quotes); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetMany(ctx, []string{"ton", "unknown", "absent"})
	if err != nil || len(got) != 2 || got["ton"] != quotes["ton"] || got["unknown"] != quotes["unknown"] {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	for key, want := range map[string]time.Duration{"ton": 4 * time.Minute, "unknown": time.Minute} {
		ttl, err := r.client.PTTL(ctx, r.prefix+key).Result()
		if err != nil || ttl > want || ttl < want-5*time.Second {
			t.Fatalf("%s TTL %v, %v", key, ttl, err)
		}
	}
}
