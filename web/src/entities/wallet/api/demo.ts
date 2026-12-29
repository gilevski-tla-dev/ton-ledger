import type { Asset, Balance, Wallet } from '../model/types'

export const wallets: Wallet[] = [
  { id: '1', label: 'Основной', network: 'ton:mainnet', address: 'UQDp4jX7demo000000000000000000000000000000aT92Kq' },
  { id: '2', label: 'Накопления', network: 'ton:mainnet', address: 'UQBM5cD8demo000000000000000000000000000000r6Vp4F' },
  { id: '3', label: 'Рабочий', network: 'ton:mainnet', address: 'UQCr7vA2demo000000000000000000000000000000xW3pLs' },
]

const ton: Asset = { kind: 'native', symbol: 'TON', amount: '1842.56', usd: '9424.69' }
const usdt: Asset = { kind: 'pinned', symbol: 'USDT', contract: 'demo-usdt', amount: '2500', usd: '2500.00' }
const portfolios: Record<string, Pick<Balance, 'total' | 'assets'>> = {
  '1': {
    total: '12989.98',
    assets: [
      ton, usdt,
      { kind: 'jetton', symbol: 'NOT', contract: 'demo-not', amount: '68500', usd: '412.37' },
      { kind: 'jetton', symbol: 'STON', contract: 'demo-ston', amount: '48.2', usd: '149.26' },
      { kind: 'jetton', symbol: 'DOGS', contract: 'demo-dogs', amount: '105000', usd: '112.23' },
      { kind: 'jetton', symbol: 'JETTON', contract: 'demo-jetton', amount: '312.7', usd: '81.20' },
      { kind: 'jetton', symbol: 'STONFI', contract: 'demo-stonfi', amount: '90.1', usd: '64.50' },
      { kind: 'jetton', symbol: 'MAJOR', contract: 'demo-major', amount: '121', usd: '54.35' },
      { kind: 'jetton', symbol: 'SCALE', contract: 'demo-scale', amount: '73.3', usd: '49.97' },
      { kind: 'jetton', symbol: 'REDO', contract: 'demo-redo', amount: '1200', usd: '36.84' },
      { kind: 'jetton', symbol: 'CATI', contract: 'demo-cati', amount: '214', usd: '31.44' },
      { kind: 'jetton', symbol: 'HMSTR', contract: 'demo-hmstr', amount: '14000', usd: '21.09' },
      { kind: 'jetton', symbol: 'FISH', contract: 'demo-fish', amount: '46300', usd: '19.12' },
      { kind: 'jetton', symbol: 'PUNK', contract: 'demo-punk', amount: '11.5', usd: '14.90' },
      { kind: 'jetton', symbol: 'DUST', contract: 'demo-dust', amount: '10506', usd: '8.62' },
      { kind: 'jetton', symbol: 'BOLT', contract: 'demo-bolt', amount: '111.56', usd: '5.53' },
      { kind: 'jetton', symbol: 'SPIN', contract: 'demo-spin', amount: '231.9', usd: '2.62' },
      { kind: 'jetton', symbol: 'RAIN', contract: 'demo-rain', amount: '102.88', usd: '1.25' },
    ],
  },
  '2': { total: '2500.00', assets: [{ ...ton, amount: '0', usd: '0.00' }, usdt] },
  '3': { total: '9424.69', assets: [ton] },
}

export function overview(id: string): Balance {
  return { ...portfolios[id], checkedAt: new Date().toISOString(), more: false, partial: false }
}
