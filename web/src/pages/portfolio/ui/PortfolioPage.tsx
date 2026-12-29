import { useState } from 'react'
import { Assets } from '@/widgets/assets'
import { Button } from '@/shared/ui'
import { useLocale } from '@/shared/i18n'
import { clock } from '@/shared/lib/format'
import { usePortfolio } from '../model/usePortfolio'
import { WalletCard } from './WalletCard'
import { WalletPicker } from './WalletPicker'
import './portfolio.css'

export function PortfolioPage() {
  const { t } = useLocale()
  const [hidden, setHidden] = useState(false)
  const { current, wallets, select, balance, busy, error, refresh } = usePortfolio()

  const reload = <Button disabled={busy} onClick={refresh}>
    {busy ? t.loading : error ? t.retry : t.refresh}
  </Button>

  if (!current || error === 'session') {
    return <main className="empty" role="status">
      <p>{busy ? t.loading : error === 'session' ? t.session : error ? t.error : t.empty}</p>
      {error !== 'session' && !busy && reload}
    </main>
  }

  return <main>
    <WalletCard key={current.id} wallet={current}
      name={current.label || t.wallet + ' ' + (wallets.indexOf(current) + 1)}
      balance={balance} hidden={hidden} toggle={() => setHidden(!hidden)}/>
    <div className="actions">
      <WalletPicker wallets={wallets} current={current} onSelect={select}/>
      {reload}
    </div>
    <section className="holdings">
      <h2>{t.assets}</h2>
      {balance && <Assets balance={balance} address={current.address} hidden={hidden}/>}
      <p className="muted" role="status">
        {busy ? t.loading : error ? t.error : <>
          {current.network.replace(':', ' ').toUpperCase()}
          {balance?.checkedAt && ' · ' + t.updated + ' ' + clock(balance.checkedAt)}
        </>}
      </p>
    </section>
  </main>
}
