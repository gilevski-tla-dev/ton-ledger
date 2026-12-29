import { useEffect, useId, useRef, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { tg } from '@/shared/telegram'
import { useLocale } from '@/shared/i18n'
import { Button } from './Button'
import './sheet.css'

type Props = { title: string; children: ReactNode; onClose: () => void }

export function Sheet({ title, children, onClose }: Props) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const { t } = useLocale()

  useEffect(() => {
    const element = dialog.current!
    element.showModal()
    const close = () => element.close()
    const back = tg?.isVersionAtLeast('6.1') ? tg.BackButton : undefined
    back?.onClick(close)
    back?.show()
    return () => {
      back?.offClick(close)
      back?.hide()
    }
  }, [])

  return <dialog className="sheet" ref={dialog} aria-labelledby={titleId}
    onClose={onClose} onClick={e => {
      if (e.target === e.currentTarget) e.currentTarget.close()
    }}>
    <div>
      <header>
        <Button variant="icon" aria-label={t.close} onClick={() => dialog.current?.close()}><X size={24}/></Button>
        <h2 id={titleId}>{title}</h2>
      </header>
      {children}
    </div>
  </dialog>
}
