import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { useLocale } from '@/shared/i18n'
import './spoiler.css'

// Concealed values never reach the DOM. All amounts use the same mask width
// relative to their font, independent of the number of digits.
export function Spoiler({ hidden, children }: { hidden: boolean; children: ReactNode }) {
  const { t } = useLocale()
  const previous = useRef(hidden)
  const reveal = previous.current && !hidden
  useLayoutEffect(() => { previous.current = hidden }, [hidden])

  if (!hidden) return <span className={reveal ? 'spoiler-reveal' : undefined}>{children}</span>
  return <span className="spoiler" role="img" aria-label={t.concealed}><Dust/></span>
}

// Reuse a single particle field even for wallets with hundreds of tokens.
const width = 176
const height = 44
const dots = Array.from({ length: 460 }, () => ({
  x: Math.random() * width,
  y: Math.random() * height,
  phase: Math.random() * Math.PI * 2,
  speed: 0.6 + Math.random() * 1.8,
  size: 1.2 + Math.random() * 2.2,
}))

function Dust() {
  const ref = useRef<HTMLCanvasElement>(null)

  useLayoutEffect(() => {
    const canvas = ref.current!
    const motion = matchMedia('(prefers-reduced-motion: reduce)')
    const offset = Math.random() * 6000
    let frame = 0
    let visible = false
    let last = 0

    function draw(time: number) {
      const ctx = canvas.getContext('2d')
      if (!ctx) return
      ctx.clearRect(0, 0, width, height)
      ctx.fillStyle = getComputedStyle(canvas).color
      for (const dot of dots) {
        const a = dot.phase + (time + offset) * dot.speed / 1000
        ctx.globalAlpha = 0.53 + 0.46 * Math.sin(2 * a)
        ctx.fillRect(dot.x + 7 * Math.sin(a), dot.y + 5 * Math.cos(a), dot.size, dot.size)
      }
    }

    function tick(time: number) {
      if (time - last >= 1000 / 30) {
        draw(time)
        last = time
      }
      frame = requestAnimationFrame(tick)
    }

    function sync() {
      cancelAnimationFrame(frame)
      if (!visible) return
      draw(performance.now())
      if (!motion.matches) frame = requestAnimationFrame(tick)
    }

    const observer = new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting
      sync()
    })
    observer.observe(canvas)
    motion.addEventListener('change', sync)
    return () => {
      observer.disconnect()
      cancelAnimationFrame(frame)
      motion.removeEventListener('change', sync)
    }
  }, [])

  return <canvas ref={ref} width={width} height={height} aria-hidden="true"/>
}
