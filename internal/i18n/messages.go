// Package i18n contains the user-facing text for TON Ledger.
package i18n

type Language string

const (
	English Language = "en"
	Russian Language = "ru"
)

// Unavailable must be readable even when the language cannot be loaded.
const Unavailable = "Settings unavailable. Please try again.\nНастройки недоступны. Попробуйте ещё раз."

type Messages struct {
	Welcome, Help            string
	HelpButton, Source, Back string
	SwitchLabel              string
	SwitchTo                 Language
}

// For falls back to English for new users and unsupported languages.
func For(lang Language) Messages {
	if lang == Russian {
		return Messages{
			Welcome:     "TON Ledger\n\nДобро пожаловать! Здесь можно сменить язык или открыть справку.",
			Help:        "TON Ledger · Справка\n\n/start — открыть меню\n/help — показать справку\n\nОтслеживание публичных адресов TON появится позже. Никогда не отправляйте сид-фразу или приватный ключ.",
			HelpButton:  "Справка",
			Source:      "Исходный код",
			Back:        "Главное меню",
			SwitchLabel: "English",
			SwitchTo:    English,
		}
	}
	return Messages{
		Welcome:     "TON Ledger\n\nWelcome! Switch languages or open Help to learn about this bot.",
		Help:        "TON Ledger · Help\n\n/start — Open the menu\n/help — Show this guide\n\nTracking public TON addresses is coming later. Never send a seed phrase or private key.",
		HelpButton:  "Help",
		Source:      "Source code",
		Back:        "Main menu",
		SwitchLabel: "Русский",
		SwitchTo:    Russian,
	}
}
