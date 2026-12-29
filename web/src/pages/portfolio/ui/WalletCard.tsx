import type { PointerEvent } from 'react'
import { Eye, EyeOff } from 'lucide-react'
import { CopyAddress } from '@/features/copy-address'
import type { Balance, Wallet } from '@/entities/wallet'
import { Button, Spoiler } from '@/shared/ui'
import { useLocale } from '@/shared/i18n'
import { decimal } from '@/shared/lib/format'
import { useCardFold } from './useCardFold'
import './wallet-card.css'

type Props = {
  wallet: Wallet
  name: string
  balance?: Balance
  hidden: boolean
  toggle: () => void
}

function tilt(event: PointerEvent<HTMLDivElement>) {
  if (event.pointerType !== 'mouse' || matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const card = event.currentTarget
  const box = card.getBoundingClientRect()
  if (box.top < 0) return
  card.style.setProperty('--tilt-x', String(2 * (event.clientX - box.left) / box.width - 1))
  card.style.setProperty('--tilt-y', String(2 * (event.clientY - box.top) / box.height - 1))
}

export function WalletCard({ wallet, name, balance, hidden, toggle }: Props) {
  const { t, ru } = useLocale()
  const stage = useCardFold()
  const native = balance?.assets.find(asset => asset.kind === 'native')
  const amount = native ? decimal(native.amount, ru) : '—'
  const total = balance?.total ? '$' + decimal(balance.total, ru) : '—'

  return <div ref={stage} className="card-stage" onPointerMove={tilt} onPointerLeave={event => {
    event.currentTarget.style.removeProperty('--tilt-x')
    event.currentTarget.style.removeProperty('--tilt-y')
  }}>
    <section className="wallet-face" aria-label={name}>
      <svg viewBox="0 0 336 200" className="glints" aria-hidden="true">
        {[[74,53,3],[176,28,5],[240,23,3],[266,42,8],[30,143,7],[64,153,3],[268,151,5],[210,178,3]].map(([x,y,r]) =>
          <path key={x} transform={`translate(${x} ${y}) scale(${r})`}
            d="M0 -1Q.1 -.1 1 0Q.1 .1 0 1Q-.1 .1 -1 0Q-.1 -.1 0 -1" />)}
      </svg>
      <div className="card-copy"><CopyAddress address={wallet.address}/></div>
      <button type="button" className="card-figures" onClick={toggle}
        aria-label={hidden ? t.reveal : undefined}>
        <span className="card-amount">
          <strong style={hidden ? undefined : { fontSize: Math.min(7, 100 / amount.length) + 'cqi' }}>
            <Spoiler hidden={hidden}>{amount}</Spoiler>
          </strong>
          <span className="ticker">{native?.symbol}</span>
        </span>
        <span className="card-total">
          {balance?.partial ? t.priced : t.total} <Spoiler hidden={hidden}>{total}</Spoiler>
        </span>
      </button>
      <Button className="privacy" variant="icon" aria-label={hidden ? t.show : t.hide} onClick={toggle}>
        {hidden ? <EyeOff size={19}/> : <Eye size={19}/>}
      </Button>
      <bdi className="card-name">{name}</bdi>
    </section>
  </div>
}
