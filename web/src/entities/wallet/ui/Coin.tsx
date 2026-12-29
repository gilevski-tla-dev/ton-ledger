import type { Asset } from '../model/types'
import './coin.css'

function TonMark() {
  return <svg viewBox="0 0 40 40" fill="none" aria-hidden="true">
    <path d="M7.5 9.5h25q3.5 0 1.7 3.2L20 34 5.8 12.7Q4 9.5 7.5 9.5ZM20 10v23"
      stroke="currentColor" strokeWidth="3.3" strokeLinejoin="round" />
  </svg>
}

export function Coin({ asset }: { asset: Asset }) {
  if (asset.kind === 'native' && asset.symbol === 'TON') {
    return <span className="coin ton"><TonMark /></span>
  }
  if (asset.kind === 'pinned' && asset.symbol === 'USDT') {
    return <span className="coin tether">
      <svg viewBox="0 0 40 40" fill="currentColor" aria-hidden="true">
        <path d="M8 7h24v5H23v7h-6v-7H8zm9 15h6v11h-6z" />
        <ellipse cx="20" cy="19" rx="16" ry="3.1" stroke="currentColor" fill="none" strokeWidth="1.6" />
      </svg>
    </span>
  }
  if (import.meta.env.DEV && asset.contract === 'demo-not') {
    return <span className="coin not"><svg viewBox="0 0 40 40" aria-hidden="true">
      <path d="M3 9h34L20 36z" fill="#fff" /><path d="M10 13h20L20 29z" fill="#202020" />
      <path d="m3 9 10 5 7 15v7zm34 0L20 36l1-8 9-15z" fill="#bbb" />
    </svg></span>
  }
  if (import.meta.env.DEV && asset.contract === 'demo-ston') {
    return <span className="coin ston"><svg viewBox="0 0 40 40" fill="white" aria-hidden="true">
      <path d="M20 2 4 22h13l-2 16 21-24H22l3-12z" />
    </svg></span>
  }
  return <span className="coin">{Array.from(asset.symbol)[0] || '?'}</span>
}
