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
	"github.com/gilevski-tla-dev/ton-ledger/internal/wallet"
)

var walletAction = regexp.MustCompile(`^(wallets|add|page:[0-9]+|(view|balance|rename|remove|confirm):[1-9][0-9]*)$`)

// A zero ID asks for an address. Otherwise the next message names a subscription.
type prompt struct {
	renameID int64
	expires  time.Time
}

func (h *handlers) wallets(ctx context.Context, b *bot.Bot, u *models.Update) {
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
	case errors.Is(err, wallet.ErrAddress):
		return ask(t, 0, t.InvalidAddress+"\n\n"+t.AskAddress), nil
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
			item, err := h.users.AddWallet(ctx, user, text, h.limit)
			if err != nil {
				return screen{}, err
			}
			return details(t, item, ""), nil
		}
		if err := h.users.RenameWallet(ctx, user, p.renameID, text); err != nil {
			return screen{}, err
		}
		action = fmt.Sprintf("view:%d", p.renameID)
	}
	op, arg, hasID := strings.Cut(action, ":")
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
		items, err := h.users.ListWallets(ctx, user)
		if err != nil {
			return screen{}, err
		}
		return list(t, items, id, h.limit), nil
	case "add":
		return ask(t, 0, t.AskAddress), nil
	case "confirm":
		if err := h.users.RemoveWallet(ctx, user, id); err != nil {
			return screen{}, err
		}
		return notice(t, t.Removed), nil
	case "view", "balance", "rename", "remove":
		item, err := h.users.GetWallet(ctx, user, id)
		if err != nil {
			return screen{}, err
		}
		switch op {
		case "balance":
			return h.balancePage(ctx, t, item), nil
		case "rename":
			return ask(t, id, t.AskLabel+"\n\n"+item.DisplayAddress()), nil
		case "remove":
			return buttons(t.AskRemove+"\n\n"+description(item),
				button(t.Confirm, "confirm:"+arg), button(t.Cancel, "view:"+arg)), nil
		default:
			return details(t, item, ""), nil
		}
	}
	return screen{}, wallet.ErrNotFound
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
	address := item.DisplayAddress()
	if item.Label == "" {
		return address
	}
	return item.Label + "\n" + address
}

func (h *handlers) balancePage(ctx context.Context, t i18n.Messages, item wallet.Wallet) screen {
	amount, err := h.balances.Balance(ctx, item.Address)
	var status string
	switch {
	case err == nil:
		status = fmt.Sprintf("%s · %s\n%s · %s UTC", t.Balance, amount, t.Checked, time.Now().UTC().Format("2006-01-02 15:04:05"))
	case errors.Is(err, wallet.ErrRateLimited):
		status = t.BalanceLimited
	case errors.Is(err, wallet.ErrNoBalanceData):
		status = t.BalanceMissing
	default:
		status = t.BalanceUnavailable
	}
	return details(t, item, status)
}

func details(t i18n.Messages, item wallet.Wallet, status string) screen {
	id := strconv.FormatInt(item.ID, 10)
	text := description(item)
	action := t.ShowBalance
	if status != "" {
		text += "\n\n" + status
		action = t.RefreshBalance
	}
	return buttons(text,
		button(action, "balance:"+id),
		button(t.Rename, "rename:"+id),
		button(t.Remove, "remove:"+id),
		button(t.Wallets, "wallets"))
}

func list(t i18n.Messages, items []wallet.Wallet, page int64, limit int) screen {
	const size = 8
	title := fmt.Sprintf("%s · %d/%d", t.Wallets, len(items), limit)
	if len(items) == 0 {
		title += "\n\n" + t.Empty
	}
	last := int64((len(items) - 1) / size)
	page = max(0, min(page, last))
	start := int(page) * size
	result := buttons(title)
	rows := &result.keyboard.InlineKeyboard
	for _, item := range items[start:min(start+size, len(items))] {
		name := item.DisplayAddress()
		if len(name) > 14 {
			name = name[:8] + "…" + name[len(name)-6:]
		}
		if item.Label != "" {
			name = item.Label + " · " + name
		}
		*rows = append(*rows, []inlineButton{button(name, fmt.Sprintf("view:%d", item.ID))})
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
	if len(items) < limit {
		*rows = append(*rows, []inlineButton{button(t.Add, "add")})
	}
	*rows = append(*rows, []inlineButton{button(t.Back, "menu")})
	return result
}
