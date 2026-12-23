import { startTransition, useEffect, useLayoutEffect, useMemo, useState, type CSSProperties } from 'react'
import { createWanted } from './wanted'

/** How many rows of a long list are drawn with its page, at least. */
export const FIRST_ROWS = 30

/** How many more follow in each later step: as many as fit in a short task. */
export const NEXT_ROWS = 200

const LOWEST_ROW_PX = 28

/** How many rows are drawn with the page: as many as a window of this height can show, whatever list it is. */
export const firstRowsIn = (height: number): number => Math.max(FIRST_ROWS, Math.ceil(height / LOWEST_ROW_PX))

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

/** The room for the first rows, enlarged where the `chosen` row lies further down: it and half a window below it. */
export const roomWith = <T>(
  items: readonly T[],
  keyOf: (item: T) => string,
  room: number,
  chosen: string | undefined,
): number => {
  if (chosen === undefined || items.length <= room) return room
  const at = items.findIndex((item) => keyOf(item) === chosen)
  return at < room ? room : at + Math.ceil(room / 2)
}

/** The keys of the rows after the next step; the same set once nothing is left to draw. */
export const drawnNext = <T>(
  items: readonly T[],
  drawn: Keys,
  keyOf: (item: T) => string,
  room: number = FIRST_ROWS + NEXT_ROWS,
): Keys => {
  if (items.length <= FIRST_ROWS) return NONE
  const next = new Set(rowsWithin(items, drawn, keyOf, room).rows.map(keyOf))
  return next.size === drawn.size && [...next].every((key) => drawn.has(key)) ? drawn : next
}

const wanted = createWanted(globalThis)

/** A long list in steps, so that it answers at once: the rows that a window can show and the ones drawn already come with the page, the others a few at a time once the reader scrolls, and all of them when the browser searches the page. `chosen` names a row that is open: it is drawn with everything above it, however far down it is.
 * `useDeferredValue` cannot do it: a page is drawn as a deferred value itself, and React does not defer twice. Hand in the same array while nothing changed, and a `keyOf` that lives outside of the component. */
export const useFirstRows = <T>(
  items: readonly T[],
  keyOf: (item: T) => string,
  chosen?: string,
): FirstRows<T> => {
  const [drawn, setDrawn] = useState<Keys>(NONE)
  const inWindow = firstRowsIn(wanted.height())
  const room = useMemo(() => roomWith(items, keyOf, inWindow, chosen), [items, keyOf, inWindow, chosen])
  const shown = useMemo(() => rowsWithin(items, drawn, keyOf, room), [items, drawn, keyOf, room])
  const whole = shown.waiting === 0
  useLayoutEffect(() => wanted.follow(), [])
  useEffect(
    function drawTheNext() {
      const draw = (all: boolean) =>
        startTransition(() => setDrawn((was) => drawnNext(items, was, keyOf, all ? items.length : undefined)))
      if (!whole) return wanted.when(draw)
      draw(true)
      return undefined
    },
    [items, drawn, keyOf, whole],
  )
  return shown
}

/** Keeps the room of the rows still to come, so that the scrollbar does not jump; the list says in `--row` how high one is. */
export const roomFor = (waiting: number): CSSProperties | undefined =>
  waiting > 0 ? { paddingBlockEnd: `calc(${waiting} * var(--row))` } : undefined
