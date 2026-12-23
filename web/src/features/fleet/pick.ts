import { useState } from 'react'
import { usePlaceQuery } from './usePlaceQuery'

/** The parameter of the address that names the row which is open beside its list. */
export const OPEN = 'open'

/** A short stable name for a long text, to keep in an address. */
export const shortKey = (text: string): string => {
  let sum = 5381
  for (const c of text) sum = (Math.imul(sum, 33) ^ (c.codePointAt(0) ?? 0)) >>> 0
  return sum.toString(36)
}

/** The row to open beside a list: the one `asked` for, else the one that was open (`kept`), else the first. */
export const pickOf = <T>(
  rows: readonly T[],
  keyOf: (row: T) => string,
  asked: string | null,
  kept: string,
): T | undefined => rows.find((r) => keyOf(r) === asked) ?? rows.find((r) => keyOf(r) === kept) ?? rows[0]

/** The row that is open beside a list. The first one opens by itself and stays open while newer rows arrive above it. */
export const usePicked = <T>(rows: readonly T[], keyOf: (row: T) => string): T | undefined => {
  const [query] = usePlaceQuery()
  const [kept, keep] = useState('')
  const picked = pickOf(rows, keyOf, query.get(OPEN), kept)
  const key = picked === undefined ? '' : keyOf(picked)
  if (key !== '' && key !== kept) keep(key)
  return picked
}
