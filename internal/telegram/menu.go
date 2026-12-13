package telegram

import (
	"github.com/go-telegram/bot/models"

	"github.com/gilevski-tla-dev/ton-ledger/internal/i18n"
)

const sourceURL = "https://github.com/gilevski-tla-dev/ton-ledger"

type screen struct {
	mode     models.ParseMode
	prompt   *prompt
	text     string
	keyboard *models.InlineKeyboardMarkup
}

func mainMenu(t i18n.Messages) screen {
	return screen{
		text: t.Welcome,
		keyboard: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: t.SwitchLabel, CallbackData: "lang:" + string(t.SwitchTo)},
				{Text: t.HelpButton, CallbackData: "help"},
			},
			{{Text: t.Wallets, CallbackData: "wallets"}},
		}},
	}
}

func helpMenu(t i18n.Messages) screen {
	return screen{
		text: t.Help,
		keyboard: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
			{{Text: t.Source, URL: sourceURL}},
			{{Text: t.Back, CallbackData: "menu"}},
		}},
	}
}
