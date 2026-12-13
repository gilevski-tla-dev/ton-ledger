package telegram

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

func walletHeader(t i18n.Messages, item wallet.Wallet) string {
	name := item.Label
	if name == "" {
		name = t.Wallet
	}
	return "💎 <b>" + html.EscapeString(name) + "</b>\n<code>" + item.DisplayAddress() + "</code>"
}

// A missing TON account state must not prevent displaying jettons.
func (h *handlers) balancePage(ctx context.Context, t i18n.Messages, item wallet.Wallet) screen {
	amount, err := h.balances.Balance(ctx, item.Address)
	var status string
	switch {
	case err == nil:
		status = amount.String()
	case errors.Is(err, wallet.ErrRateLimited):
		status = t.BalanceLimited
	case errors.Is(err, wallet.ErrNoBalanceData):
		status = t.BalanceMissing
	default:
		status = t.BalanceUnavailable
	}
	tokens, tokenErr := h.balances.Jettons(ctx, item.Address, 0)
	text := walletHeader(t, item) + "\n\n💰 <b>" + t.Balance + "</b>\n" + status
	text += tokenText(t, tokens, tokenErr, true)
	if err == nil || tokenErr == nil {
		text += "\n\n🕒 " + t.Checked + " · " + time.Now().UTC().Format("2006-01-02 15:04:05") + " UTC"
	}
	id := strconv.FormatInt(item.ID, 10)
	return screen{text: text, mode: models.ParseModeHTML, keyboard: &models.InlineKeyboardMarkup{InlineKeyboard: [][]inlineButton{
		{button(t.RefreshBalance, "balance:"+id), button(t.Tokens, "jettons:"+id+":0")},
		{button(t.Rename, "rename:"+id), button(t.Remove, "remove:"+id)},
		{button(t.BackWallets, "wallets")},
	}}}
}

func (h *handlers) tokenPage(ctx context.Context, t i18n.Messages, item wallet.Wallet, page int) screen {
	tokens, err := h.balances.Jettons(ctx, item.Address, page)
	id := strconv.FormatInt(item.ID, 10)
	text := walletHeader(t, item) + fmt.Sprintf("\n\n<b>%s · %d</b>", t.Tokens, page+1) + tokenText(t, tokens, err, false)
	callback := func(n int) string { return fmt.Sprintf("jettons:%s:%d", id, n) }
	var nav []inlineButton
	if page > 0 {
		nav = append(nav, button(t.PrevTokens, callback(page-1)))
	}
	if tokens.More {
		nav = append(nav, button(t.NextTokens, callback(page+1)))
	}
	if err != nil {
		nav = append(nav, button(t.RefreshBalance, callback(page)))
	}
	var rows [][]inlineButton
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []inlineButton{button(t.BackWallet, "view:"+id)})
	return screen{text: text, mode: models.ParseModeHTML, keyboard: &models.InlineKeyboardMarkup{InlineKeyboard: rows}}
}

func tokenText(t i18n.Messages, page wallet.JettonPage, err error, preview bool) string {
	if err != nil {
		return "\n" + t.TokenError
	}
	var lines []string
	if page.USDT != "" {
		lines = append(lines, page.USDT+" USDT")
	} else if page.USDTUnavailable {
		lines = append(lines, t.USDTError)
	}
	tokens := page.Tokens
	if preview && len(tokens) > 0 {
		lines = append(lines, "\n🪙 <b>"+t.OtherTokens+"</b>")
		tokens = tokens[:min(3, len(tokens))]
	}
	for _, token := range tokens {
		name := token.Symbol
		if name == "" {
			name = "Jetton"
		}
		amount := token.Amount
		if token.BaseUnits {
			amount += " " + t.BaseUnits
		}
		line := html.EscapeString(amount + " " + name)
		if !preview || token.Symbol == "" {
			line += " · <code>" + html.EscapeString(token.Master) + "</code>"
		}
		lines = append(lines, line)
	}
	if preview && (len(page.Tokens) > len(tokens) || page.More) {
		lines = append(lines, t.MoreTokens)
	}
	if page.Hidden > 0 {
		lines = append(lines, fmt.Sprintf("%s · %d", t.HiddenTokens, page.Hidden))
	}
	if len(lines) == 0 {
		return "\n" + t.NoTokens
	}
	return "\n" + strings.Join(lines, "\n")
}
