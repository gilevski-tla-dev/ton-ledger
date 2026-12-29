import { useLayoutEffect, useRef } from 'react'

// Follow the exit of the untransformed stage. Driving the fold from the
// visible fraction also works in Telegram WebViews without view timelines.
export function useCardFold() {
  const stage = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    const element = stage.current!
    const motion = matchMedia('(prefers-reduced-motion: reduce)')
    let frame = 0
    let previous = -1

    function update() {
      frame = 0
      const { top, height } = element.getBoundingClientRect()
      const progress = motion.matches || !height ? 0 : Math.min(1, Math.max(0, -top / height))
      if (previous === progress) return
      previous = progress

      // Web A's Money card leans back, shrinks to 80% and fades in its last quarter.
      const angle = Math.max(0, 90 * Math.sqrt(progress) - 10 * (1 - progress))
      element.style.setProperty('--fold-angle', angle + 'deg')
      element.style.setProperty('--fold-shift', 40 * progress + '%')
      element.style.setProperty('--fold-scale', String(1 - 0.2 * progress))
      element.style.opacity = String(Math.min(1, 4 * (1 - progress)))
    }

    function schedule() {
      if (!frame) frame = requestAnimationFrame(update)
    }

    update()
    window.addEventListener('scroll', schedule, { passive: true })
    window.addEventListener('resize', schedule)
    motion.addEventListener('change', schedule)
    return () => {
      cancelAnimationFrame(frame)
      window.removeEventListener('scroll', schedule)
      window.removeEventListener('resize', schedule)
      motion.removeEventListener('change', schedule)
    }
  }, [])

  return stage
}
