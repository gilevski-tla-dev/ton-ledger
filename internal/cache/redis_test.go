package cache

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

// Exercise go-redis command construction and decoding without a socket.
type commands map[string]string

func (h commands) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h commands) ProcessHook(_ redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		if cmd.Name() != "mget" {
			return fmt.Errorf("unexpected command %s", cmd.Name())
		}
		args := cmd.Args()[1:]
		rows := make([]any, len(args))
		for i, key := range args {
			if v, ok := h[key.(string)]; ok {
				rows[i] = v
			}
		}
		cmd.(*redis.SliceCmd).SetVal(rows)
		return nil
	}
}
func (h commands) ProcessPipelineHook(_ redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(_ context.Context, cmds []redis.Cmder) error {
		for _, cmd := range cmds {
			args := cmd.Args()
			if cmd.Name() != "set" || len(args) != 5 || !strings.EqualFold(fmt.Sprint(args[3]), "px") {
				return fmt.Errorf("unexpected pipeline %v", args)
			}
			h[args[1].(string)] = string(args[2].([]byte))
		}
		return nil
	}
}
func TestRedisCommands(t *testing.T) {
	r := NewRedis("127.0.0.1:6379", "", 0, time.Minute, 5*time.Minute)
	defer r.Close()
	h := commands{"price:v2:corrupt": "not json"}
	r.client.AddHook(h)
	now := time.Now().UTC().Add(-500 * time.Millisecond)
	data := map[string]wallet.Quote{"ton:mainnet:usd:native": {PriceUSD: "0.001234567890123456789", UpdatedAt: now}, "other": {Missing: true, UpdatedAt: now}}
	if err := r.SetMany(t.Context(), data); err != nil {
		t.Fatal(err)
	}
	if len(h) != 3 || h["price:v2:ton:mainnet:usd:native"] == "" {
		t.Fatal(h)
	}
	out, err := r.GetMany(t.Context(), []string{"other", "corrupt", "absent", "ton:mainnet:usd:native"})
	if err != nil || len(out) != 2 || out["ton:mainnet:usd:native"] != data["ton:mainnet:usd:native"] || out["other"] != data["other"] {
		t.Fatalf("round trip %v %v", out, err)
	}
}
