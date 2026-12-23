import { useEffect, useState } from 'react'
import { prefersReducedMotion } from '../lib/motion'

/** True while `open`, and for `ms` after it turns false, so an exit animation can play before unmounting. */
export const useLinger = (open: boolean, ms: number): boolean => {
  const [lingering, setLingering] = useState(open)
  if (open && !lingering) setLingering(true)
  useEffect(
    function endLinger() {
      if (open || !lingering) return undefined
      const timer = setTimeout(() => setLingering(false), prefersReducedMotion() ? 0 : ms)
      return () => clearTimeout(timer)
    },
    [open, lingering, ms],
  )
  return open || lingering
}
