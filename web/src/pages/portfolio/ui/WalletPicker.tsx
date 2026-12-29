import { useState } from 'react'
import { Check, Wallet as WalletIcon } from 'lucide-react'
import type { Wallet } from '@/entities/wallet'
import { Button, Island, ListItem, Sheet } from '@/shared/ui'
import { useLocale } from '@/shared/i18n'
import { short } from '@/shared/lib/format'

type Props = { wallets: Wallet[]; current: Wallet; onSelect: (id: string) => void }

export function WalletPicker({ wallets, current, onSelect }: Props) {
  const [open, setOpen] = useState(false)
  const { t } = useLocale()

  return <>
    <Button aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(true)}>
      {t.wallets}
    </Button>
    {open && <Sheet title={t.wallets} onClose={() => setOpen(false)}>
      <Island>
        {wallets.map((wallet, index) => <ListItem key={wallet.id}
          aria-pressed={wallet.id === current.id}
          before={<WalletIcon className="wallet-icon" size={24}/>}
          title={wallet.label || t.wallet + ' ' + (index + 1)}
          description={short(wallet.address)}
          after={wallet.id === current.id && <Check size={22}/>}
          onClick={() => {
            onSelect(wallet.id)
            setOpen(false)
          }}/>
        )}
      </Island>
      <p className="muted">{t.info}</p>
    </Sheet>}
  </>
}
