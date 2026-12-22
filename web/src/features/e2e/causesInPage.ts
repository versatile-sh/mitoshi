import type { Cause } from './derive'
import type { E2ETest } from './types'

/** A cause as the list draws it: the tests in the page, and how many more it broke. */
export type CausePart = { cause: Cause; tests: readonly E2ETest[]; left: number }

const FIRST = 10

const partOf = (cause: Cause, whole: boolean): CausePart => {
  const left = whole || cause.tests.length <= FIRST + 1 ? 0 : cause.tests.length - FIRST
  return { cause, left, tests: cause.tests.slice(0, cause.tests.length - left) }
}

const rowsOf = (p: CausePart): number => 1 + p.tests.length + (p.left > 0 || p.cause.more > 0 ? 1 : 0)

/** What tells a cause from the others of its run: tools can share an error, and the tests without one have none. */
export const causeKey = (c: Pick<Cause, 'framework' | 'id'>): string => `${c.framework}|${c.id}`

/** The causes with the first tests of each, or with every test when its key is in `whole`, and how many rows they take. */
export const causesInPage = (
  causes: readonly Cause[],
  whole: ReadonlySet<string>,
): { parts: CausePart[]; rows: number } => {
  const parts = causes.map((c) => partOf(c, whole.has(causeKey(c))))
  return { parts, rows: parts.reduce((n, p) => n + rowsOf(p), 0) }
}

/** The causes and tests in the first `limit` rows. */
export const firstRows = (parts: readonly CausePart[], limit: number): CausePart[] => {
  const out: CausePart[] = []
  let room = limit
  for (const p of parts) {
    if (room <= 0) break
    const rows = rowsOf(p)
    out.push(rows <= room ? p : { ...p, tests: p.tests.slice(0, room - 1), left: 0 })
    room -= rows
  }
  return out
}
