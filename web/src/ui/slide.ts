import { useLayoutEffect, useRef, type RefObject } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'

type Box = { x: number; y: number; w: number; h: number }

type Run = { played: Animation[]; from: Box; to: Box }

type Mark = { el: HTMLElement; run: Run | null }

const boxIn = (list: HTMLElement, el: HTMLElement): Box => {
  const l = list.getBoundingClientRect()
  const b = el.getBoundingClientRect()
  return { x: b.left - l.left + list.scrollLeft, y: b.top - l.top + list.scrollTop, w: b.width, h: b.height }
}

/** Where a mark is between two boxes, `k` of the way. */
export const between = (a: Box, b: Box, k: number): Box => ({
  x: a.x + (b.x - a.x) * k,
  y: a.y + (b.y - a.y) * k,
  w: a.w + (b.w - a.w) * k,
  h: a.h + (b.h - a.h) * k,
})

/** The transform that draws the mark of box `to` over box `from`. */
export const overlay = (from: Box, to: Box): string =>
  `translate(${from.x - to.x}px, ${from.y - to.y}px) scale(${to.w ? from.w / to.w : 1}, ${to.h ? from.h / to.h : 1})`

const seenAt = (run: Run): Box | null => {
  const k = run.played[0]?.effect?.getComputedTiming().progress
  return typeof k === 'number' ? between(run.from, run.to, k) : null
}

const slid = (
  box: HTMLElement,
  before: Mark,
  el: HTMLElement,
  marks: readonly ('::before' | '::after')[],
): Run => {
  const from = (before.run ? seenAt(before.run) : null) ?? boxIn(box, before.el)
  for (const a of before.run?.played ?? []) a.cancel()
  const to = boxIn(box, el)
  const played = marks.map((pseudoElement) =>
    el.animate(
      [
        { transform: overlay(from, to), transformOrigin: '0 0' },
        { transform: 'none', transformOrigin: '0 0' },
      ],
      { duration: MOTION.settle, easing: EASE.settle, pseudoElement },
    ),
  )
  return { played, from, to }
}

/** Slides the mark of a list to its active item from the item that had it before, from where it is when it still moves.
 * `active` finds that item and `marks` are the pseudo-elements that draw the mark; at rest the mark is plain CSS on the item. The places are read once the browser has laid the page out, so that a click never waits for a layout of its own. */
export const useSlide = (
  list: RefObject<HTMLElement | null>,
  active: string,
  marks: readonly ('::before' | '::after')[],
  on: unknown,
): void => {
  const was = useRef<Mark | null>(null)
  useLayoutEffect(
    function slideMark() {
      const box = list.current
      const el = box?.querySelector<HTMLElement>(active)
      const before = was.current
      if (!box || !el) {
        was.current = null
        return undefined
      }
      if (before?.el === el) return undefined
      if (!before || typeof ResizeObserver === 'undefined' || prefersReducedMotion()) {
        was.current = { el, run: null }
        return undefined
      }
      const laidOut = new ResizeObserver(() => {
        laidOut.disconnect()
        was.current = { el, run: before.el.isConnected ? slid(box, before, el, marks) : null }
      })
      laidOut.observe(el)
      return () => laidOut.disconnect()
    },
    [list, active, marks, on],
  )
}
