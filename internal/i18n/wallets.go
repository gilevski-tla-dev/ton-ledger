package i18n

type WalletText struct {
	Balance, ShowBalance, RefreshBalance, Checked                    string
	BalanceUnavailable, BalanceLimited, BalanceMissing               string
	Wallets, Empty, Add, Rename, Remove, Confirm, Cancel             string
	AskAddress, AskLabel, AskRemove                                  string
	InvalidAddress, InvalidLabel, Duplicate, Limit, Missing, Removed string
}

var russianWallets = WalletText{
	Balance: "Баланс", ShowBalance: "Показать баланс TON", RefreshBalance: "Обновить баланс", Checked: "Проверено",
	BalanceUnavailable: "Не удалось получить баланс TON. Попробуйте ещё раз позже.",
	BalanceLimited:     "Слишком много запросов. Подождите несколько секунд и обновите баланс.",
	BalanceMissing:     "У TON Center пока нет данных об этом адресе.",
	Wallets:            "Мои кошельки", Empty: "Список пока пуст.", Add: "Добавить адрес", Rename: "Переименовать",
	Remove: "Удалить из списка", Confirm: "Да, удалить", Cancel: "Отмена",
	AskAddress:     "Пришлите публичный адрес TON в основной сети (EQ…, UQ… или raw). Никогда не отправляйте сид-фразу или приватный ключ.",
	AskLabel:       "Пришлите новое название одним сообщением (1–40 символов).",
	AskRemove:      "Удалить этот адрес из вашего списка?",
	InvalidAddress: "Проверьте адрес и сеть. Поддерживаются только адреса основной сети TON.",
	InvalidLabel:   "Используйте от 1 до 40 печатных символов в одной строке.",
	Duplicate:      "Этот адрес уже есть в вашем списке.", Limit: "Достигнут лимит кошельков.",
	Missing: "В вашем списке нет такого адреса.", Removed: "Адрес удалён из вашего списка.",
}

var englishWallets = WalletText{
	Balance: "Balance", ShowBalance: "Show TON balance", RefreshBalance: "Refresh balance", Checked: "Checked",
	BalanceUnavailable: "Could not load the TON balance. Please try again later.",
	BalanceLimited:     "Too many requests. Wait a few seconds and refresh the balance.",
	BalanceMissing:     "TON Center has no data for this address yet.",
	Wallets:            "My wallets", Empty: "Your list is empty.", Add: "Add address", Rename: "Rename",
	Remove: "Remove from list", Confirm: "Yes, remove", Cancel: "Cancel",
	AskAddress:     "Send a public TON mainnet address (EQ…, UQ… or raw). Never send a seed phrase or private key.",
	AskLabel:       "Send a new name in one message (1–40 characters).",
	AskRemove:      "Remove this address from your list?",
	InvalidAddress: "Check the address and network. Only TON mainnet addresses are supported.",
	InvalidLabel:   "Use 1–40 printable characters on one line.",
	Duplicate:      "This address is already in your list.", Limit: "Wallet limit reached.",
	Missing: "This address is no longer in your list.", Removed: "Address removed from your list.",
}
