import { useEffect, useState } from 'react'
import { Check, Copy } from 'lucide-react'
import { useLocale } from '@/shared/i18n'
import { Button } from '@/shared/ui'
import { short } from '@/shared/lib/format'
import './copy-address.css'

export function CopyAddress({ address, full = false }: { address: string; full?: boolean }) {
  const { t } = useLocale()
  const [status, setStatus] = useState<'idle' | 'copied' | 'manual'>('idle')

  useEffect(() => {
    if (status !== 'copied') return
    const timeout = setTimeout(() => setStatus('idle'), 1800)
    return () => clearTimeout(timeout)
  }, [status])

  async function copy() {
    try {
      await navigator.clipboard.writeText(address)
      setStatus('copied')
    } catch {
      setStatus('manual')
    }
  }

  if (status === 'manual') {
    return <input className="manual-address" aria-label={t.copy} readOnly value={address}
      ref={input => { input?.select() }} onClick={e => e.currentTarget.select()} />
  }

  const done = status === 'copied'
  return <Button variant="text" className="copy-address" aria-label={done ? t.copied : t.copy} onClick={copy}>
    {done ? t.copied : full ? address : short(address)}
    {done ? <Check size={16}/> : <Copy size={15}/>}
  </Button>
}
