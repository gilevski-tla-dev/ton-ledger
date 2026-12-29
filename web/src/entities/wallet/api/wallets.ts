import { request } from '@/shared/api'
import { demo } from '@/shared/telegram'
import type { Wallet, Balance } from '../model/types'

export async function list(signal: AbortSignal): Promise<Wallet[]> {
  if (import.meta.env.DEV && demo) return (await import('./demo')).wallets
  return request('/wallets', signal)
}

export async function overview(id: string, signal: AbortSignal): Promise<Balance> {
  if (import.meta.env.DEV && demo) return (await import('./demo')).overview(id)
  return request('/wallets/' + encodeURIComponent(id), signal)
}
