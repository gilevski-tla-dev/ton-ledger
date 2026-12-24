package telegram

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
	"github.com/gilevski-tla-dev/ton-ledger/internal/service"
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

var walletAction = regexp.MustCompile(`^(wallets|add|network:[a-z0-9_-]{1,24}:[a-z0-9_-]{1,24}|page:[0-9]+|(tokens|jettons):[1-9][0-9]*:[0-9]{1,9}|(view|balance|rename|remove|confirm):[1-9][0-9]*)$`)

// A zero ID asks for an address. Otherwise the next message names a subscription.
type prompt struct {
	network  wallet.Network
	renameID int64
	expires  time.Time
}

func (h *handlers) showWallets(ctx context.Context, b *bot.Bot, u *models.Update) {
	h.show(ctx, b, u.Message.Chat.ID, 0, "wallets")
}

func (h *handlers) input(ctx context.Context, b *bot.Bot, u *models.Update) {
	id := u.Message.Chat.ID
	value, ok := h.pending.LoadAndDelete(id)
	if !ok {
		return
	}
	p := value.(*prompt)
	if time.Now().Before(p.expires) {
		h.display(ctx, b, id, 0, "", p, u.Message.Text)
	}
}

func (h *handlers) waitForInput(id int64, p *prompt) {
	const ttl = 5 * time.Minute
	p.expires = time.Now().Add(ttl)
	h.pending.Store(id, p)
	time.AfterFunc(ttl, func() { h.pending.CompareAndDelete(id, p) })
}

func (h *handlers) walletScreen(ctx context.Context, user int64, t i18n.Messages, action string, p *prompt, text string) (screen, error) {
	page, err := h.walletOperation(ctx, user, t, action, p, text)
	switch {
	case errors.Is(err, wallet.ErrNetwork):
		return notice(t, t.NetworkUnavailable), nil
	case p != nil && errors.Is(err, wallet.ErrAddress):
		return h.addressPrompt(t, p.network, t.InvalidAddress+"\n\n"), nil
	case p != nil && errors.Is(err, wallet.ErrLabel):
		return ask(t, p.renameID, t.InvalidLabel), nil
	case errors.Is(err, wallet.ErrDuplicate):
		return notice(t, t.Duplicate), nil
	case errors.Is(err, wallet.ErrLimit):
		return notice(t, t.Limit), nil
	case errors.Is(err, wallet.ErrNotFound):
		return notice(t, t.Missing), nil
	default:
		return page, err
	}
}

func (h *handlers) walletOperation(ctx context.Context, user int64, t i18n.Messages, action string, p *prompt, text string) (screen, error) {
	if p != nil {
		if p.renameID == 0 {
			overview, err := h.balances.AddAndOverview(ctx, user, p.network, text)
			if err != nil {
				return screen{}, err
			}
			return balancePage(t, overview), nil
		}
		if err := h.wallets.Rename(ctx, user, p.renameID, text); err != nil {
			return screen{}, err
		}
		return h.showBalance(ctx, user, p.renameID, t)
	}
	op, arg, hasID := strings.Cut(action, ":")
	if op == "network" {
		chain, env, _ := strings.Cut(arg, ":")
		return h.addressPrompt(t, wallet.Network{Chain: chain, Environment: env}, ""), nil
	}
	// Buttons on messages sent before the network registry used "jettons".
	if op == "jettons" {
		op = "tokens"
	}
	var tokenPage int
	if op == "tokens" {
		var n string
		arg, n, _ = strings.Cut(arg, ":")
		var err error
		tokenPage, err = strconv.Atoi(n)
		if err != nil || tokenPage < 0 {
			return screen{}, wallet.ErrNotFound
		}
	}
	var id int64
	if hasID {
		var err error
		id, err = strconv.ParseInt(arg, 10, 64)
		if err != nil {
			return screen{}, wallet.ErrNotFound
		}
	}
	switch op {
	case "wallets", "page":
		items, err := h.wallets.List(ctx, user)
		if err != nil {
			return screen{}, err
		}
		return list(t, items, id), nil
	case "add":
		var choices []inlineButton
		for _, info := range h.wallets.Networks() {
			choices = append(choices, button(info.Name+" · "+info.ID.Environment, "network:"+info.ID.String()))
		}
		choices = append(choices, button(t.Cancel, "wallets"))
		return buttons(t.ChooseNetwork, choices...), nil
	case "confirm":
		if err := h.wallets.Remove(ctx, user, id); err != nil {
			return screen{}, err
		}
		return notice(t, t.Removed), nil
	case "view", "balance":
		return h.showBalance(ctx, user, id, t)
	case "tokens":
		result, err := h.balances.Tokens(ctx, user, id, tokenPage)
		if err != nil {
			return screen{}, err
		}
		return tokensPage(t, result), nil
	case "rename", "remove":
		item, err := h.wallets.Get(ctx, user, id)
		if err != nil {
			return screen{}, err
		}
		if op == "rename" {
			return ask(t, id, t.AskLabel+"\n\n"+item.DisplayAddress), nil
		}
		return buttons(t.AskRemove+"\n\n"+description(item),
			button(t.Confirm, "confirm:"+arg), button(t.Cancel, "view:"+arg)), nil
	}
	return screen{}, wallet.ErrNotFound
}

func (h *handlers) addressPrompt(t i18n.Messages, network wallet.Network, prefix string) screen {
	for _, info := range h.wallets.Networks() {
		if info.ID != network {
			continue
		}
		text := prefix + t.AskAddress + " · " + info.Name + " (" + info.ID.Environment + ")"
		if info.AddressHint != "" {
			text += "\n" + info.AddressHint
		}
		page := ask(t, 0, text+"\n\n"+fmt.Sprintf(t.ProviderNotice, info.Source))
		page.prompt.network = network
		return page
	}
	return notice(t, t.NetworkUnavailable)
}

func (h *handlers) showBalance(ctx context.Context, user, id int64, t i18n.Messages) (screen, error) {
	overview, err := h.balances.Overview(ctx, user, id)
	if errors.Is(err, wallet.ErrNetwork) {
		return buttons(t.NetworkUnavailable, button(t.Remove, fmt.Sprintf("remove:%d", id)), button(t.BackWallets, "wallets")), nil
	}
	if err != nil {
		return screen{}, err
	}
	return balancePage(t, overview), nil
}

type inlineButton = models.InlineKeyboardButton

func button(text, action string) inlineButton {
	return inlineButton{Text: text, CallbackData: action}
}

func buttons(text string, choices ...inlineButton) screen {
	keyboard := &models.InlineKeyboardMarkup{}
	for _, choice := range choices {
		keyboard.InlineKeyboard = append(keyboard.InlineKeyboard, []inlineButton{choice})
	}
	return screen{text: text, keyboard: keyboard}
}

func ask(t i18n.Messages, id int64, text string) screen {
	page := buttons(text, button(t.Cancel, "wallets"))
	page.prompt = &prompt{renameID: id}
	return page
}

func notice(t i18n.Messages, text string) screen {
	return buttons(text, button(t.Wallets, "wallets"))
}

func description(item wallet.Wallet) string {
	address := item.DisplayAddress
	if item.Label == "" {
		return item.NetworkName + " · " + address
	}
	return item.Label + " · " + item.NetworkName + "\n" + address
}

func list(t i18n.Messages, wallets service.WalletList, page int64) screen {
	items := wallets.Items
	const size = 8
	title := fmt.Sprintf("%s · %d/%d", t.Wallets, len(items), wallets.Limit)
	if len(items) == 0 {
		title += "\n\n" + t.Empty
	}
	last := int64((len(items) - 1) / size)
	page = max(0, min(page, last))
	start := int(page) * size
	result := buttons(title)
	rows := &result.keyboard.InlineKeyboard
	for _, item := range items[start:min(start+size, len(items))] {
		name := item.DisplayAddress
		if len(name) > 14 {
			name = name[:8] + "…" + name[len(name)-6:]
		}
		if item.Label != "" {
			name = item.Label + " · " + name
		}
		*rows = append(*rows, []inlineButton{button(item.NetworkName+" · "+name, fmt.Sprintf("view:%d", item.ID))})
	}
	var nav []inlineButton
	if page > 0 {
		nav = append(nav, button("←", fmt.Sprintf("page:%d", page-1)))
	}
	if page < last {
		nav = append(nav, button("→", fmt.Sprintf("page:%d", page+1)))
	}
	if len(nav) > 0 {
		*rows = append(*rows, nav)
	}
	if wallets.CanAdd() {
		*rows = append(*rows, []inlineButton{button(t.Add, "add")})
	}
	*rows = append(*rows, []inlineButton{button(t.Back, "menu")})
	return result
}
