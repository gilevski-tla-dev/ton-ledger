// Package i18n contains the user-facing text for TON Ledger.
package i18n

type Language string

const (
	English Language = "en"
	Russian Language = "ru"
)

// Unavailable must be readable even when the language cannot be loaded.
const Unavailable = "Service unavailable. Please try again.\nСервис недоступен. Попробуйте ещё раз."

type Messages struct {
	WalletText
	Welcome, Help            string
	HelpButton, Source, Back string
	SwitchLabel              string
	SwitchTo                 Language
}

// For falls back to English for new users and unsupported languages.
func For(lang Language) Messages {
	if lang == Russian {
		return Messages{
			WalletText:  russianWallets,
			Welcome:     "💎 TON Ledger\n\nДобро пожаловать! Добавьте публичный адрес TON в список кошельков.",
			Help:        "💎 TON Ledger · Справка\n\n/start — открыть меню\n/help — показать справку\n/wallets — управлять адресами TON\n/cancel — отменить ввод\n\nПри добавлении и открытии кошелька бот отправляет публичный адрес в TON Center и показывает баланс TON и токенов.\n\n🔐 Никогда не отправляйте сид-фразу или приватный ключ.",
			HelpButton:  "❓ Справка",
			Source:      "💻 Исходный код",
			Back:        "🏠 Главное меню",
			SwitchLabel: "English",
			SwitchTo:    English,
		}
	}
	return Messages{
		WalletText:  englishWallets,
		Welcome:     "💎 TON Ledger\n\nWelcome! Add a public TON address to your wallet list.",
		Help:        "💎 TON Ledger · Help\n\n/start — Open the menu\n/help — Show this guide\n/wallets — Manage TON addresses\n/cancel — Cancel input\n\nWhen you add or open a wallet, the bot sends its public address to TON Center to display TON and token balances.\n\n🔐 Never send a seed phrase or private key.",
		HelpButton:  "❓ Help",
		Source:      "💻 Source code",
		Back:        "🏠 Main menu",
		SwitchLabel: "Русский",
		SwitchTo:    Russian,
	}
}
