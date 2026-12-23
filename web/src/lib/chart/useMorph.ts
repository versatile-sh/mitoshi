import { useLayoutEffect, useRef } from 'react'
import { MOTION, prefersReducedMotion } from '../motion'

export type MorphSpec<T> = {
  origin: (shown: T | null, next: T) => T | null
  mix: (from: T, to: T, k: number) => T
  paint: (now: T) => void
}

/** The settle curve of the motion tokens as a function of elapsed time from 0 to 1. */
export const settle = (t: number): number => 1 - (1 - t) ** 4

export const lerp = (a: number, b: number, k: number): number => a + (b - a) * k

/** Moves the marks of a drawing from what is on screen to `next` by writing to them once a frame, without rendering.
 * `origin` answers where the move starts, or null when `next` stays as React drew it; a new `next` takes over from the frame shown. */
export const useMorph = <T>(next: T, spec: MorphSpec<T>): void => {
  const shown = useRef<T | null>(null)
  const midway = useRef(false)
  const how = useRef(spec)
  how.current = spec
  useLayoutEffect(
    function morph() {
      const { origin, mix, paint } = how.current
      const draw = (now: T): void => {
        shown.current = now
        midway.current = now !== next
        paint(now)
      }
      const from = prefersReducedMotion() ? null : origin(shown.current, next)
      if (from === null) {
        if (midway.current) draw(next)
        shown.current = next
        return undefined
      }
      let frame = 0
      let started = 0
      const step = (now: number): void => {
        started ||= now
        const k = Math.min(1, (now - started) / MOTION.morph)
        draw(k === 1 ? next : mix(from, next, settle(k)))
        if (k < 1) frame = requestAnimationFrame(step)
      }
      draw(from)
      frame = requestAnimationFrame(step)
      return () => cancelAnimationFrame(frame)
    },
    [next],
  )
}
