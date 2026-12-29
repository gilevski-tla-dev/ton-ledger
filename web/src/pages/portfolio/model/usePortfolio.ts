import { useEffect, useState } from 'react'
import { getBalance, listWallets, type Balance, type Wallet } from '@/entities/wallet'

export function usePortfolio() {
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [selected, setSelected] = useState('')
  const [balance, setBalance] = useState<Balance>()
  const [error, setError] = useState('')
  const [revision, setRevision] = useState(0)
  const [listing, setListing] = useState(true)
  const current = wallets.find(item => item.id === selected) ?? wallets[0]

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    listWallets(signal).then(items => {
      if (!signal.aborted) setWallets(items)
    }).catch(e => {
      if (!signal.aborted) setError(e.message)
    }).finally(() => {
      if (!signal.aborted) setListing(false)
    })
    return () => controller.abort()
  }, [revision])

  useEffect(() => {
    if (!current || listing || error) return
    const controller = new AbortController()
    const { signal } = controller
    getBalance(current.id, signal).then(result => {
      if (!signal.aborted) setBalance(result)
    }).catch(e => {
      if (!signal.aborted) setError(e.message)
    })
    return () => controller.abort()
  }, [current, listing, error])

  function select(id: string) {
    if (id === current?.id) return
    setBalance(undefined)
    setSelected(id)
    setError('')
  }

  function refresh() {
    setBalance(undefined)
    setListing(true)
    setError('')
    setRevision(n => n + 1)
  }

  const busy = listing || Boolean(current && !balance && !error)
  return { wallets, current, select, balance, busy, error, refresh }
}
