import type { ComponentPropsWithoutRef, PointerEvent } from 'react'
import './controls.css'

type Props = ComponentPropsWithoutRef<'button'> & {
  variant?: 'pill' | 'icon' | 'text' | 'row'
}

// As in Web A, the wave starts under the pointer. The native button keeps
// keyboard activation and focus behavior even with animations disabled.
function ripple(event: PointerEvent<HTMLButtonElement>) {
  if (event.button !== 0 || !event.isPrimary || matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const root = event.currentTarget
  const box = root.getBoundingClientRect()
  const x = event.clientX - box.left
  const y = event.clientY - box.top
  const radius = Math.hypot(Math.max(x, box.width - x), Math.max(y, box.height - y))
  root.style.setProperty('--wave-x', x + 'px')
  root.style.setProperty('--wave-y', y + 'px')
  root.style.setProperty('--wave-size', 2 * radius + 'px')
  root.querySelector('.wave')?.animate([
    { transform: 'scale(0)', opacity: 1 },
    { opacity: 1, offset: 0.35 },
    { transform: 'scale(1)', opacity: 0 },
  ], { duration: 700, easing: 'ease-out' })
}

export function Button({ variant = 'pill', className = '', children, onPointerDown, ...props }: Props) {
  return <button type="button" className={`control ${variant} ${className}`}
    onPointerDown={event => {
      onPointerDown?.(event)
      if (!event.defaultPrevented) ripple(event)
    }} {...props}>
    <span className="wave" aria-hidden="true"/>
    {children}
  </button>
}
