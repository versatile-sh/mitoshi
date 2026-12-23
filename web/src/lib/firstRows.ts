import { startTransition, useEffect, useMemo, useState, type CSSProperties } from 'react'

/** How many rows of a long list are drawn at once: more than a window shows. */
export const FIRST_ROWS = 30

/** How many more follow in each later step: as many as fit in a short task. */
export const NEXT_ROWS = 200

/** The rows to draw now, and how many are still to come. */
export type FirstRows<T> = { rows: readonly T[]; waiting: number }

type Keys = ReadonlySet<string>

const NONE: Keys = new Set()

/** The rows of `items` that are drawn already and the first `room` of the others, in the order of `items`. */
export const rowsWithin = <T>(
  items: readonly T[],
  drawn: Keys,
  keyOf: (item: T) => string,
  room: number = FIRST_ROWS,
): FirstRows<T> => {
  if (items.length <= room) return { rows: items, waiting: 0 }
  let left = room
  const rows = items.filter((item) => {
    if (drawn.has(keyOf(item))) return true
    left -= 1
    return left >= 0
  })
  const waiting = items.length - rows.length
  return waiting === 0 ? { rows: items, waiting } : { rows, waiting }
}

/** The keys of the rows after the next step; the same set once nothing is left to draw. */
export const drawnNext = <T>(items: readonly T[], drawn: Keys, keyOf: (item: T) => string): Keys => {
  if (items.length <= FIRST_ROWS) return NONE
  const next = new Set(rowsWithin(items, drawn, keyOf, FIRST_ROWS + NEXT_ROWS).rows.map(keyOf))
  return next.size === drawn.size && [...next].every((key) => drawn.has(key)) ? drawn : next
}

/** A long list in steps, so that it answers at once: the first rows and the ones on screen already, then the others a few at a time, each as soon as the browser has shown the step before.
 * `useDeferredValue` cannot do it: a page is drawn as a deferred value itself, and React does not defer twice. Hand in the same array while nothing changed, and a `keyOf` that lives outside of the component. */
export const useFirstRows = <T>(items: readonly T[], keyOf: (item: T) => string): FirstRows<T> => {
  const [drawn, setDrawn] = useState<Keys>(NONE)
  useEffect(
    function drawTheNext() {
      startTransition(() => setDrawn((was) => drawnNext(items, was, keyOf)))
    },
    [items, drawn, keyOf],
  )
  return useMemo(() => rowsWithin(items, drawn, keyOf), [items, drawn, keyOf])
}

/** Keeps the room of the rows still to come, so that the scrollbar does not jump; the list says in `--row` how high one is. */
export const roomFor = (waiting: number): CSSProperties | undefined =>
  waiting > 0 ? { paddingBlockEnd: `calc(${waiting} * var(--row))` } : undefined
