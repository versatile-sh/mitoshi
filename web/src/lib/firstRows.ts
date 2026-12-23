import { startTransition, useEffect, useMemo, useState } from 'react'

/** How many rows of a long list are drawn at once: more than a window shows. */
export const FIRST_ROWS = 30

/** The rows to draw now, and how many are still to come. */
export type FirstRows<T> = { rows: readonly T[]; waiting: number }

const NONE: readonly never[] = []

/** The first rows and those that `drawn` has already, in the order of `items`; all of them once `drawn` is that very list. */
export const firstRowsOf = <T>(
  items: readonly T[],
  drawn: readonly T[],
  keyOf: (item: T) => string,
  first: number = FIRST_ROWS,
): FirstRows<T> => {
  if (drawn === items || items.length <= first) return { rows: items, waiting: 0 }
  const had = new Set(drawn.map(keyOf))
  const rows = items.filter((item, i) => i < first || had.has(keyOf(item)))
  return { rows, waiting: items.length - rows.length }
}

/** A long list in two steps, so that it answers at once: the first rows and the ones on screen already, then the rest as soon as the browser has shown them.
 * `useDeferredValue` cannot do it: a page is drawn as a deferred value itself, and React does not defer twice. Hand in the same array while nothing changed, and a `keyOf` that lives outside of the component. */
export const useFirstRows = <T>(items: readonly T[], keyOf: (item: T) => string): FirstRows<T> => {
  const [drawn, setDrawn] = useState<readonly T[]>(NONE)
  useEffect(
    function drawTheRest() {
      startTransition(() => setDrawn(items.length > FIRST_ROWS ? items : NONE))
    },
    [items],
  )
  return useMemo(() => firstRowsOf(items, drawn, keyOf), [items, drawn, keyOf])
}
