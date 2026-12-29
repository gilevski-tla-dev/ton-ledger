import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Moon, Sun } from 'lucide-react'
import './base.css'
import { PortfolioPage } from '@/pages/portfolio'
import { LocaleContext, useLocale } from '@/shared/i18n'
import { Button } from '@/shared/ui'
import { demo, tg } from '@/shared/telegram'

function App() {
  const [language, setLanguage] = useState<'ru' | 'en'>(demo || navigator.language.startsWith('ru') ? 'ru' : 'en')
  const [dark, setDark] = useState(tg ? tg.colorScheme === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches)

  useEffect(() => {
    tg?.ready()
    tg?.expand()
    const sync = () => setDark(tg?.colorScheme === 'dark')
    tg?.onEvent('themeChanged', sync)
    return () => tg?.offEvent('themeChanged', sync)
  }, [])

  useEffect(() => {
    document.documentElement.lang = language
    document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  }, [language, dark])

  return <LocaleContext.Provider value={language}>
    <PortfolioPage/>
    <Controls dark={dark} toggleTheme={() => setDark(!dark)}
      toggleLanguage={() => setLanguage(language === 'ru' ? 'en' : 'ru')}/>
  </LocaleContext.Provider>
}

type ControlsProps = { dark: boolean; toggleTheme: () => void; toggleLanguage: () => void }

function Controls({ dark, toggleTheme, toggleLanguage }: ControlsProps) {
  const { t, ru } = useLocale()
  const language = <Button variant="text" aria-label={t.language} onClick={toggleLanguage}>{ru ? 'EN' : 'RU'}</Button>
  if (!demo) return <footer>{language}</footer>
  return <header className="demo-bar">
    <strong>TON Ledger</strong>
    <span>{t.demo}</span>
    {language}
    <Button variant="icon" aria-label={t.theme} onClick={toggleTheme}>{dark ? <Sun size={20}/> : <Moon size={20}/>}</Button>
  </header>
}

createRoot(document.getElementById('root')!).render(<App/>)
