export type Wallet = {
  id: string
  label: string
  network: string
  address: string
}

export type Asset = {
  kind: 'native' | 'pinned' | 'jetton'
  symbol: string
  contract?: string
  amount: string
  baseUnits?: boolean
  usd: string
}

export type Balance = {
  total: string
  partial: boolean
  more: boolean
  checkedAt: string
  staleAt?: string
  assets: Asset[]
}
