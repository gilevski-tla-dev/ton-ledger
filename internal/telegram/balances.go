package telegram

import (
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

func walletHeader(t i18n.Messages, item wallet.Wallet) string {
	name := item.Label
	if name == "" {
		name = t.Wallet
	}
	return "💎 <b>" + html.EscapeString(name) + "</b>\n<code>" + item.DisplayAddress() + "</code>"
}

func balancePage(t i18n.Messages, result service.Overview) screen {
	item := result.Wallet
	amount, err := result.TON, result.TONErr
	var status string
	switch {
	case err == nil:
		status = amount.String() + assetUSD(t, result.USD, wallet.NativeTON)
	case errors.Is(err, wallet.ErrRateLimited):
		status = t.BalanceLimited
	case errors.Is(err, wallet.ErrNoBalanceData):
		status = t.BalanceMissing
	default:
		status = t.BalanceUnavailable
	}
	value := t.NoValue
	if result.USD.Total != "" {
		label := t.Value
		if result.USD.Partial {
			label = t.PartialValue
		}
		value = label + " ≈ " + dollars(t, result.USD.Total)
	}
	text := walletHeader(t, item) + "\n\n💵 <b>" + value + "</b>\n\n💰 <b>" + t.Balance + "</b>\n" + status
	text += tokenText(t, result.Jettons, result.JettonErr, true, result.USD)
	if !result.CheckedAt.IsZero() {
		text += "\n\n🕒 " + t.Checked + " · " + result.CheckedAt.Format("2006-01-02 15:04:05") + " UTC"
	}
	id := strconv.FormatInt(item.ID, 10)
	return screen{text: text, mode: models.ParseModeHTML, keyboard: &models.InlineKeyboardMarkup{InlineKeyboard: [][]inlineButton{
		{button(t.RefreshBalance, "balance:"+id), button(t.Tokens, "jettons:"+id+":0")},
		{button(t.Rename, "rename:"+id), button(t.Remove, "remove:"+id)},
		{button(t.BackWallets, "wallets")},
	}}}
}

func tokensPage(t i18n.Messages, result service.TokenPage) screen {
	item, page := result.Wallet, result.Page
	id := strconv.FormatInt(item.ID, 10)
	tokens, err := result.Jettons, result.JettonErr
	text := walletHeader(t, item) + fmt.Sprintf("\n\n<b>%s · %d</b>", t.Tokens, page+1) + tokenText(t, tokens, err, false, result.USD)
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

func tokenText(t i18n.Messages, page wallet.JettonPage, err error, preview bool, usd service.Valuation) string {
	if err != nil {
		return "\n" + t.TokenError + priceNotes(t, usd)
	}
	var lines []string
	if page.USDT != "" {
		lines = append(lines, page.USDT+" USDT"+assetUSD(t, usd, wallet.USDTMaster))
	} else if page.USDTUnavailable {
		lines = append(lines, t.USDTError)
	}
	if preview && len(page.Tokens) > 0 {
		lines = append(lines, "\n🪙 <b>"+t.OtherTokens+"</b>")
	}
	for _, token := range page.Tokens {
		name := token.Symbol
		if name == "" {
			name = "Jetton"
		}
		amount := token.Amount
		if token.BaseUnits {
			amount += " " + t.BaseUnits
		}
		line := html.EscapeString(amount+" "+name) + assetUSD(t, usd, token.Master)
		if !preview || token.Symbol == "" {
			line += "\n<code>" + token.DisplayMasterAddress() + "</code>"
		}
		lines = append(lines, line)
	}
	if preview && page.More {
		lines = append(lines, t.MoreTokens)
	}
	if page.Hidden > 0 {
		lines = append(lines, fmt.Sprintf("%s · %d", t.HiddenTokens, page.Hidden))
	}
	if len(lines) == 0 {
		return "\n" + t.NoTokens + priceNotes(t, usd)
	}
	return "\n" + strings.Join(lines, "\n") + priceNotes(t, usd)
}

func dollars(t i18n.Messages, value string) string {
	units, cents, _ := strings.Cut(value, ".")
	for i := len(units) - 3; i > 0; i -= 3 {
		units = units[:i] + t.GroupMark + units[i:]
	}
	return "$" + units + t.DecimalMark + cents
}

func assetUSD(t i18n.Messages, usd service.Valuation, asset string) string {
	if value := usd.Values[asset]; value != "" {
		return " ≈ " + dollars(t, value)
	}
	return ""
}

func priceNotes(t i18n.Messages, usd service.Valuation) string {
	var notes string
	if usd.Unpriced > 0 {
		notes = fmt.Sprintf("\n\n⚠️ %s · %d", t.Unpriced, usd.Unpriced)
	}
	if !usd.OldestStale.IsZero() {
		notes += "\n🕓 " + t.StalePrices + " " + usd.OldestStale.UTC().Format("15:04:05") + " UTC"
	}
	return notes
}
