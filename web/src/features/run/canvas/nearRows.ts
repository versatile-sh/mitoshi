import { createExternalStore, type ExternalStore } from '../../../lib/externalStore'

/** Some rows of a list in a row: the first of them, and the one after the last. */
export type RowRange = { first: number; last: number }

const BLOCK = 16

const firstBelow = (y: number, count: number, topOf: (row: number) => number): number => {
  let low = 0
  let high = count
  while (low < high) {
    const middle = (low + high) >> 1
    if (topOf(middle) < y) low = middle + 1
    else high = middle
  }
  return low
}

/** The rows between two heights and some around them, in whole blocks, so that a scroll changes them rarely. */
export const rangeOf = (
  from: number,
  to: number,
  count: number,
  topOf: (row: number) => number,
): RowRange => ({
  first: Math.max(0, (Math.floor(firstBelow(from, count, topOf) / BLOCK) - 1) * BLOCK),
  last: (Math.ceil(firstBelow(to, count, topOf) / BLOCK) + 1) * BLOCK,
})

/** Watches which rows of a list are on the screen or close to it, whichever part of the page scrolls. */
export type NearRows = {
  range: ExternalStore<RowRange>
  attach: (list: HTMLElement | null) => (() => void) | undefined
}

export const createNearRows = (): NearRows => {
  const range = createExternalStore<RowRange>({ first: 0, last: BLOCK * 4 })
  return {
    range,
    attach: (list) => {
      if (!list) return undefined
      const look = (): void => {
        const { top } = list.getBoundingClientRect()
        const rows = list.children
        const topOf = (row: number): number => {
          const el = rows[row]
          return el instanceof HTMLElement ? el.offsetTop : 0
        }
        const next = rangeOf(-top, innerHeight - top, rows.length, topOf)
        const now = range.get()
        if (next.first !== now.first || next.last !== now.last) range.set(next)
      }
      const sizes = new ResizeObserver(look)
      sizes.observe(list)
      document.addEventListener('scroll', look, { capture: true, passive: true })
      addEventListener('resize', look)
      return () => {
        sizes.disconnect()
        document.removeEventListener('scroll', look, { capture: true })
        removeEventListener('resize', look)
      }
    },
  }
}
