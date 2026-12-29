declare global {
  interface Window {
    Telegram?: {
      WebApp: {
        initData: string
        colorScheme: 'dark' | 'light'
        BackButton?: {
          show(): void
          hide(): void
          onClick(callback: () => void): void
          offClick(callback: () => void): void
        }
        isVersionAtLeast(version: string): boolean
        ready(): void
        expand(): void
        onEvent(event: 'themeChanged', callback: () => void): void
        offEvent(event: 'themeChanged', callback: () => void): void
      }
    }
  }
}

export const tg = window.Telegram?.WebApp
export const demo = import.meta.env.DEV && !tg?.initData
