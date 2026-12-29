import { useState } from 'react'
import { ChevronRight } from 'lucide-react'
import { CopyAddress } from '@/features/copy-address'
import { Coin, type Asset, type Balance } from '@/entities/wallet'
import { useLocale } from '@/shared/i18n'
import { clock, decimal, short } from '@/shared/lib/format'
import { Island, ListItem, Sheet, Spoiler } from '@/shared/ui'
import './assets.css'

type Props = { balance: Balance; address: string; hidden: boolean }

export function Assets({ balance, address, hidden }: Props) {
  const { t, ru } = useLocale()
  const [asset, setAsset] = useState<Asset>()
  const notes = [
    !balance.total ? t.unavailable : balance.partial && t.partial,
    balance.staleAt && t.stale + ' ' + clock(balance.staleAt),
    balance.more && t.more,
  ].filter(Boolean)
  const amount = (item: Asset) => <>
    <Spoiler hidden={hidden}>{decimal(item.amount, ru)}</Spoiler> {item.baseUnits ? t.units : item.symbol}
  </>
  const price = (item: Asset) => <Spoiler hidden={hidden}>
    {item.usd ? '$' + decimal(item.usd, ru) : '—'}
  </Spoiler>

  return <>
    {balance.assets.length > 0 && <Island>
      {balance.assets.map(item =>
        <ListItem key={item.contract || item.kind} onClick={() => setAsset(item)} aria-haspopup="dialog"
          before={<Coin asset={item}/>}
          title={item.symbol || short(item.contract || address)}
          description={amount(item)}
          after={<><span>{price(item)}</span><ChevronRight className="asset-arrow" size={17}/></>}/>
      )}
    </Island>}
    {notes.length > 0 && <p className="muted" role="status">{notes.join(' · ')}</p>}
    {asset && <Sheet title={asset.symbol || t.assets} onClose={() => setAsset(undefined)}>
      <div className="details">
        <Coin asset={asset}/>
        <strong>{amount(asset)}</strong>
        <span>{price(asset)}</span>
        <p className="muted">{asset.contract ? t.master : t.address}</p>
        <CopyAddress address={asset.contract || address} full/>
      </div>
    </Sheet>}
  </>
}
