// Package miniapp serves the read-only Telegram Mini App.
package miniapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"

	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

type subscription struct {
	ID      int64  `json:"id,string"`
	Label   string `json:"label"`
	Address string `json:"address"`
	Network string `json:"network"`
}

type asset struct {
	Kind      string `json:"kind"`
	Symbol    string `json:"symbol"`
	Contract  string `json:"contract,omitempty"`
	Amount    string `json:"amount"`
	BaseUnits bool   `json:"baseUnits,omitempty"`
	USD       string `json:"usd"`
}

type balance struct {
	Total     string  `json:"total"`
	Partial   bool    `json:"partial"`
	More      bool    `json:"more"`
	CheckedAt string  `json:"checkedAt"`
	StaleAt   string  `json:"staleAt,omitempty"`
	Assets    []asset `json:"assets"`
}

func present(o service.Overview) balance {
	b := balance{
		Total: o.USD.Total, Partial: o.USD.Partial, More: o.Tokens.More,
		Assets: []asset{},
	}
	if !o.CheckedAt.IsZero() {
		b.CheckedAt = o.CheckedAt.Format(time.RFC3339)
	}
	if !o.USD.OldestStale.IsZero() {
		b.StaleAt = o.USD.OldestStale.Format(time.RFC3339)
	}
	if o.NativeErr == nil {
		b.Assets = append(b.Assets, asset{Kind: "native", Symbol: o.Native.Symbol,
			Amount: o.Native.Amount, USD: o.USD.Values[wallet.Native]})
	}
	add := func(kind string, item wallet.Asset) {
		contract := item.DisplayContract
		if contract == "" {
			contract = item.Contract
		}
		b.Assets = append(b.Assets, asset{Kind: kind, Symbol: item.Symbol, Contract: contract,
			Amount: item.Amount, BaseUnits: item.BaseUnits, USD: o.USD.Values[item.Contract]})
	}
	if o.Tokens.Pinned.Contract != "" {
		add("pinned", o.Tokens.Pinned)
	}
	for _, item := range o.Tokens.Items {
		add("jetton", item)
	}
	return b
}

type listService interface {
	List(context.Context, int64) (service.WalletList, error)
}

type portfolioService interface {
	Portfolio(context.Context, int64, int64) (service.Overview, error)
}

func Handler(token string, wallets listService, balances portfolioService) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.Dir("web/dist")))
	mux.HandleFunc("GET /api/", http.NotFound)

	auth := func(next func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "tma ")
			data, err := bot.ValidateWebAppInitData(raw, token)
			now := time.Now().Unix()
			if !ok || err != nil || data.User == nil || data.User.ID <= 0 ||
				int64(data.AuthDate) < now-3600 || int64(data.AuthDate) > now+30 {
				http.Error(w, "invalid or expired Telegram session", http.StatusUnauthorized)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
			defer cancel()
			next(w, r.WithContext(ctx), data.User.ID)
		}
	}
	mux.HandleFunc("GET /api/wallets", auth(func(w http.ResponseWriter, r *http.Request, user int64) {
		list, err := wallets.List(r.Context(), user)
		if err != nil {
			http.Error(w, "wallets unavailable", http.StatusServiceUnavailable)
			return
		}
		items := make([]subscription, 0, len(list.Items))
		for _, item := range list.Items {
			items = append(items, subscription{item.ID, item.Label, item.DisplayAddress, item.Network.String()})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(items)
	}))
	mux.HandleFunc("GET /api/wallets/{id}", auth(func(w http.ResponseWriter, r *http.Request, user int64) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			http.NotFound(w, r)
			return
		}
		o, err := balances.Portfolio(r.Context(), user, id)
		if errors.Is(err, wallet.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "balance unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(present(o))
	}))
	return mux
}
