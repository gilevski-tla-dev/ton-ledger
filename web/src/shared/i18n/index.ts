import { createContext, useContext } from 'react'

const translations = {
  ru: {
    demo: 'Демо', total: 'Всего', priced: 'Учтено', concealed: 'Сумма скрыта', reveal: 'Раскрыть баланс',
    wallets: 'Кошельки', wallet: 'Кошелёк', assets: 'Активы',
    copied: 'Скопировано', copy: 'Скопировать адрес', refresh: 'Обновить', updated: 'Обновлено',
    show: 'Показать суммы', hide: 'Скрыть суммы', theme: 'Сменить тему', language: 'Switch to English',
    loading: 'Загрузка…', retry: 'Повторить', empty: 'Добавьте публичный адрес в боте через /wallets.',
    session: 'Откройте приложение заново через меню Telegram-бота.',
    error: 'Не удалось получить данные.', partial: 'Оценка неполная', unavailable: 'Оценка недоступна',
    stale: 'Курсы на', more: 'Загружена только часть токенов. Попробуйте обновить.',
    units: 'баз. ед.', close: 'Закрыть',
    info: 'Управляйте адресами в Telegram с помощью команды /wallets.',
    master: 'Контракт токена', address: 'Адрес кошелька',
  },
  en: {
    demo: 'Demo', total: 'Total', priced: 'Priced', concealed: 'Amount hidden', reveal: 'Reveal balance',
    wallets: 'Wallets', wallet: 'Wallet', assets: 'Assets',
    copied: 'Copied', copy: 'Copy address', refresh: 'Refresh', updated: 'Updated',
    show: 'Show amounts', hide: 'Hide amounts', theme: 'Change theme', language: 'Переключить на русский',
    loading: 'Loading…', retry: 'Retry', empty: 'Add a public address in the bot using /wallets.',
    session: 'Reopen this app from the Telegram bot menu.',
    error: 'Could not load data.', partial: 'Partial estimate', unavailable: 'Value unavailable',
    stale: 'Rates as of', more: 'Some tokens could not be loaded. Try refreshing.',
    units: 'base units', close: 'Close',
    info: 'Manage addresses in Telegram with the /wallets command.',
    master: 'Token contract', address: 'Wallet address',
  },
}

export const LocaleContext = createContext<'ru' | 'en'>('en')

export function useLocale() {
  const language = useContext(LocaleContext)
  return { ru: language === 'ru', t: translations[language] }
}
