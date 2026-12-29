// Keep the original precision, including values larger than Number.MAX_SAFE_INTEGER.
export function decimal(value: string, ru: boolean) {
  const [whole, fraction] = value.split('.')
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ru ? '\u00a0' : ',')
  return fraction ? grouped + (ru ? ',' : '.') + fraction : grouped
}

export function clock(iso: string) {
  return new Date(iso).toLocaleTimeString('en-GB', { hour12: false })
}

export function short(address: string) {
  return address.length > 16 ? address.slice(0, 7) + '…' + address.slice(-6) : address
}
