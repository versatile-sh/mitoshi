import { MOTION, prefersReducedMotion } from '../../../lib/motion'
import { clamp } from '../../../lib/stats'

export type Glide = { run: (step: (share: number) => void) => void; stop: () => void }

const settle = (t: number): number => 1 - (1 - t) ** 3

/** One movement at a time: it calls `step` in each frame with how far it is, from 0 to 1, or once with 1 when the reader wants no movement. */
export const createGlide = (): Glide => {
  let frame = 0
  const stop = (): void => cancelAnimationFrame(frame)
  return {
    run: (step) => {
      stop()
      if (prefersReducedMotion()) {
        step(1)
        return
      }
      const begin = performance.now()
      const next = (now: number): void => {
        const share = settle(clamp((now - begin) / MOTION.morph, 0, 1))
        if (share < 1) frame = requestAnimationFrame(next)
        step(share)
      }
      frame = requestAnimationFrame(next)
    },
    stop,
  }
}
