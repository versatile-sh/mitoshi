import { useLayoutEffect, useRef, type RefObject } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'

export type Share = { key: string; value: number }

type Span = { from: number; size: number }

/** Where each part of a stacked bar starts and how much of the bar it takes, from 0 to 1. */
export const spansOf = (parts: readonly Share[]): Map<string, Span> => {
  const total = parts.reduce((sum, p) => sum + p.value, 0)
  let from = 0
  return new Map(
    parts.map((p) => {
      const size = total > 0 ? p.value / total : 0
      const span = { from, size }
      from += size
      return [p.key, span]
    }),
  )
}

/** The transform that draws a part of a bar `width` pixels long where it stood before; a part that is new opens from its own start. */
export const spanFrom = (was: Span | undefined, now: Span, width: number): string =>
  was
    ? `translateX(${(was.from - now.from) * width}px) scaleX(${now.size > 0 ? was.size / now.size : 1})`
    : 'scaleX(0)'

/** Moves the parts of a stacked bar from the shares they had to the ones they have. The bar draws `parts` as its children, in their order. */
export const useShares = (bar: RefObject<HTMLElement | null>, parts: readonly Share[]): void => {
  const shown = useRef<Map<string, Span> | null>(null)
  const next = useRef(parts)
  next.current = parts
  const key = parts.map((p) => `${p.key}:${p.value}`).join()
  useLayoutEffect(
    function moveShares() {
      const was = shown.current
      const now = spansOf(next.current)
      shown.current = now
      const el = bar.current
      if (!was || was.size === 0 || !el || prefersReducedMotion() || typeof el.animate !== 'function') return
      const width = el.clientWidth
      const drawn = Array.from(el.children)
      next.current.forEach((p, i) => {
        drawn[i]?.animate(
          [
            { transform: spanFrom(was.get(p.key), now.get(p.key)!, width), transformOrigin: '0 50%' },
            { transform: 'none', transformOrigin: '0 50%' },
          ],
          { duration: MOTION.morph, easing: EASE.settle },
        )
      })
    },
    [bar, key],
  )
}
