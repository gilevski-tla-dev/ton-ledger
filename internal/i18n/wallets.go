package i18n

type WalletText struct {
	ChooseNetwork, NetworkUnavailable, ProviderNotice, UnknownToken                            string
	Value, NoValue, PartialValue, Unpriced, StalePrices, DecimalMark, GroupMark                string
	Wallet, BackWallet, BackWallets, OtherTokens, MoreTokens                                   string
	Tokens, NextTokens, PrevTokens, NoTokens, HiddenTokens, BaseUnits, TokenError, PinnedError string
	Balance, RefreshBalance, Checked                                                           string
	BalanceUnavailable, BalanceLimited, BalanceMissing                                         string
	Wallets, Empty, Add, Rename, Remove, Confirm, Cancel                                       string
	AskAddress, AskLabel, AskRemove                                                            string
	InvalidAddress, InvalidLabel, Duplicate, Limit, Missing, Removed                           string
}

var russianWallets = WalletText{
	Value: "Стоимость кошелька", NoValue: "Стоимость недоступна", PartialValue: "Частичная оценка", Unpriced: "Без оценки", StalePrices: "Использованы сохранённые цены от", DecimalMark: ",", GroupMark: " ",
	Wallet: "Кошелёк", BackWallet: "⬅️ К кошельку", BackWallets: "⬅️ Мои кошельки", OtherTokens: "Другие токены", MoreTokens: "Весь список — в разделе «🪙 Токены».",
	Tokens: "🪙 Токены", NextTokens: "Далее ➡️", PrevTokens: "⬅️ Назад",
	NoTokens: "Нет токенов с положительным балансом.", HiddenTokens: "Скрыто фильтром", BaseUnits: "мин. ед.",
	TokenError: "⚠️ Не удалось загрузить токены. Обновите баланс позже.", PinnedError: "⚠️ Не удалось проверить закреплённый токен.",

	Balance: "Баланс", RefreshBalance: "🔄 Обновить", Checked: "Обновлено",
	BalanceUnavailable: "⚠️ Не удалось получить баланс монеты. Попробуйте ещё раз позже.",
	BalanceLimited:     "⚠️ Слишком много запросов. Подождите несколько секунд и обновите баланс.",
	BalanceMissing:     "⚠️ У провайдера пока нет данных об этом адресе.",
	Wallets:            "👛 Мои кошельки", Empty: "📭 Список пока пуст.", Add: "➕ Добавить адрес", Rename: "✏️ Название",
	Remove: "🗑 Удалить", Confirm: "🗑 Да, удалить", Cancel: "↩️ Отмена",
	ChooseNetwork: "🌐 Выберите сеть", NetworkUnavailable: "⚠️ Эта сеть сейчас недоступна.", UnknownToken: "Токен",
	AskAddress:     "📥 Пришлите публичный адрес",
	ProviderNotice: "Для проверки баланса бот отправит адрес провайдеру %s. Никогда не отправляйте сид-фразу или приватный ключ.",
	AskLabel:       "✏️ Пришлите новое название одним сообщением (1–40 символов).",
	AskRemove:      "⚠️ Удалить этот адрес из вашего списка?",
	InvalidAddress: "⚠️ Проверьте адрес и сеть.",
	InvalidLabel:   "⚠️ Используйте от 1 до 40 печатных символов в одной строке.",
	Duplicate:      "⚠️ Этот адрес уже есть в вашем списке.", Limit: "⚠️ Достигнут лимит кошельков.",
	Missing: "⚠️ В вашем списке нет такого адреса.", Removed: "✅ Адрес удалён из вашего списка.",
}

var englishWallets = WalletText{
	Value: "Wallet value", NoValue: "Value unavailable", PartialValue: "Partial estimate", Unpriced: "Unpriced assets", StalePrices: "Using cached prices from", DecimalMark: ".", GroupMark: ",",
	Wallet: "Wallet", BackWallet: "⬅️ Back to wallet", BackWallets: "⬅️ My wallets", OtherTokens: "Other tokens", MoreTokens: "See 🪙 Tokens for the full list.",
	Tokens: "🪙 Tokens", NextTokens: "Next ➡️", PrevTokens: "⬅️ Back",
	NoTokens: "No nonzero token balances.", HiddenTokens: "Filtered tokens", BaseUnits: "base units",
	TokenError: "⚠️ Could not load tokens. Refresh the balance later.", PinnedError: "⚠️ Could not check the featured token.",

	Balance: "Balance", RefreshBalance: "🔄 Refresh", Checked: "Updated",
	BalanceUnavailable: "⚠️ Could not load the native balance. Please try again later.",
	BalanceLimited:     "⚠️ Too many requests. Wait a few seconds and refresh the balance.",
	BalanceMissing:     "⚠️ The provider has no data for this address yet.",
	Wallets:            "👛 My wallets", Empty: "📭 Your list is empty.", Add: "➕ Add address", Rename: "✏️ Rename",
	Remove: "🗑 Remove", Confirm: "🗑 Yes, remove", Cancel: "↩️ Cancel",
	ChooseNetwork: "🌐 Choose a network", NetworkUnavailable: "⚠️ This network is currently unavailable.", UnknownToken: "Token",
	AskAddress:     "📥 Send a public address",
	ProviderNotice: "The bot sends this address to %s to check the balance. Never send a seed phrase or private key.",
	AskLabel:       "✏️ Send a new name in one message (1–40 characters).",
	AskRemove:      "⚠️ Remove this address from your list?",
	InvalidAddress: "⚠️ Check the address and network.",
	InvalidLabel:   "⚠️ Use 1–40 printable characters on one line.",
	Duplicate:      "⚠️ This address is already in your list.", Limit: "⚠️ Wallet limit reached.",
	Missing: "⚠️ This address is no longer in your list.", Removed: "✅ Address removed from your list.",
}
