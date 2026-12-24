package cache

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type fakeRedis struct {
	reads, writes int
	err           error
	data          map[string]wallet.Quote
}

func (r *fakeRedis) GetMany(context.Context, []string) (map[string]wallet.Quote, error) {
	r.reads++
	if r.err != nil {
		return nil, r.err
	}
	return r.data, nil
}
func (r *fakeRedis) SetMany(context.Context, map[string]wallet.Quote) error {
	r.writes++
	return r.err
}

func TestRedisOutage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		r := &fakeRedis{data: map[string]wallet.Quote{"ton": {PriceUSD: "1", UpdatedAt: time.Now()}}}
		c := NewFallback(r)
		get := func() string { q, _ := c.GetMany(ctx, []string{"ton"}); return q["ton"].PriceUSD }
		if get() != "1" {
			t.Fatal("initial read")
		}
		r.err = errors.New("offline")
		if get() != "1" {
			t.Fatal("lost quote on read failure")
		}
		time.Sleep(29 * time.Second)
		c.SetMany(ctx, map[string]wallet.Quote{"ton": {PriceUSD: "2", UpdatedAt: time.Now()}})
		if get() != "2" || r.reads != 2 || r.writes != 0 {
			t.Fatal("Redis circuit did not open")
		}
		time.Sleep(time.Second)
		r.err = nil
		if get() != "2" || r.reads != 3 {
			t.Fatal("older Redis value replaced fallback")
		}
		r.err = errors.New("write failed")
		c.SetMany(ctx, map[string]wallet.Quote{"ton": {PriceUSD: "3", UpdatedAt: time.Now()}})
		if get() != "3" || r.writes != 1 || r.reads != 3 {
			t.Fatal("lost quote on write failure")
		}
	})
}

func TestLocalCacheBound(t *testing.T) {
	c := NewFallback(nil)
	for i := range 4097 {
		c.SetMany(t.Context(), map[string]wallet.Quote{strconv.Itoa(i): {PriceUSD: "2"}})
	}
	if len(c.entries) != 4096 || c.entries["0"] != nil || c.entries["4096"] == nil {
		t.Fatal("local cache eviction")
	}
}
