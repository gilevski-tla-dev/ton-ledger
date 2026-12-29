import { tg } from '@/shared/telegram'

export async function request<T>(path: string, signal: AbortSignal): Promise<T> {
  if (!tg?.initData) throw new Error('session')
  const response = await fetch('/api' + path, {
    headers: { Authorization: 'tma ' + tg.initData },
    redirect: 'error',
    signal,
  })
  if (!response.ok) throw new Error(response.status === 401 ? 'session' : 'unavailable')
  return response.json()
}
