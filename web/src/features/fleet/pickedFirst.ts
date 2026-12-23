import { useMemo, useState } from 'react'

/** What a list with boxes puts at its top (`first`), the picked names it last saw, and the row whose box was pressed. */
export type Order = { seen: readonly string[]; first: readonly string[]; pressed: string | null }

const same = (a: readonly string[], b: readonly string[]): boolean =>
  a.length === b.length && a.every((id) => b.includes(id))

/** The names that are picked after a press on the box of `id`. */
export const ticked = (picked: readonly string[], id: string): string[] =>
  picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id]

/** The order once `picked` changed: what was picked elsewhere goes to the top, a box pressed in the list moves nothing. */
export const orderAfter = (was: Order, picked: readonly string[]): Order => {
  const { seen, first, pressed } = was
  if (same(seen, picked)) return was
  const here = pressed !== null && seen.includes(pressed) !== picked.includes(pressed)
  return { seen: picked, first: here ? first : picked, pressed: null }
}

/** The rows named by `first`, then the others, each part as it was sorted; `blank` makes the row of a name that has none. */
export const pickedFirst = <T extends { id: string }>(
  rows: readonly T[],
  first: readonly string[],
  blank?: (id: string) => T,
): readonly T[] => {
  if (first.length === 0) return rows
  const top = rows.filter((r) => first.includes(r.id))
  const unknown = blank ? first.filter((id) => !rows.some((r) => r.id === id)).map(blank) : []
  return [...top, ...unknown, ...rows.filter((r) => !first.includes(r.id))]
}

export type PickedFirst<T> = {
  rows: readonly T[]
  picked: readonly string[]
  onPick: ((id: string) => void) | undefined
  /** The row of a picked name that the list does not know, so that its box can be cleared; hand in one that lives outside of the component. */
  blank?: (id: string) => T
}

/** A ranked list whose rows narrow the page: what the address or a filter picked stands at its top, and nothing moves under the pointer when a box is pressed. */
export const usePickedFirst = <T extends { id: string }>({
  rows,
  picked,
  onPick,
  blank,
}: PickedFirst<T>): [rows: readonly T[], onPick: ((id: string) => void) | undefined] => {
  const [order, setOrder] = useState<Order>({ seen: picked, first: picked, pressed: null })
  const now = orderAfter(order, picked)
  if (now !== order) setOrder(now)
  const { first } = now
  const sorted = useMemo(() => pickedFirst(rows, first, blank), [rows, first, blank])
  const press = (id: string): void => {
    setOrder((was) => ({ ...was, pressed: id }))
    onPick?.(id)
  }
  return [sorted, onPick ? press : undefined]
}
