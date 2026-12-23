import type { LiveSpec } from './liveResults'

/** The rows the live list starts with, and adds with each click. */
export const STEP = 100

/** The rows it starts with where the page scrolls past it, so that the machines under it stay near. */
export const FEW = 20

/** The most rows the live list puts in the page, however many results come. */
export const MAX_ROWS = 500

/** A list cut to some rows, and the rows, spec files and tests that it leaves out. */
export type Cut = { specs: LiveSpec[]; left: { rows: number; specs: number; tests: number } }

const headsOf = (s: LiveSpec): number => (s.whole ? 2 : 1)

const testsIn = (specs: readonly LiveSpec[]): number => specs.reduce((n, s) => n + s.tests.length, 0)

/** Whether two results of a spec file draw the same rows. */
export const isSameSpec = (a: LiveSpec, b: LiveSpec): boolean =>
  a === b || (a.key === b.key && JSON.stringify(a) === JSON.stringify(b))

/** The rows a list of specs takes: one for each spec file, each file that failed as a whole and each test. */
export const rowsIn = (specs: readonly LiveSpec[]): number =>
  specs.reduce((n, s) => n + headsOf(s), testsIn(specs))

/** The first `size` rows of a list, newest first; the tests of its last spec file are cut when they do not fit. */
export const cutRows = (specs: readonly LiveSpec[], size: number): Cut => {
  const kept: LiveSpec[] = []
  let room = size
  for (const s of specs) {
    if (room < headsOf(s)) break
    room -= headsOf(s)
    kept.push(s.tests.length > room ? { ...s, tests: s.tests.slice(0, room) } : s)
    room -= Math.min(room, s.tests.length)
  }
  return {
    specs: kept,
    left: {
      rows: rowsIn(specs) - rowsIn(kept),
      specs: specs.length - kept.length,
      tests: testsIn(specs) - testsIn(kept),
    },
  }
}

/** How many rows to show of `total`, at least `first`, when the reader left the `older` ones out: rows that arrive later push nothing off the end. */
export const sizeOf = (total: number, older: number, first = STEP): number =>
  Math.min(MAX_ROWS, Math.max(first, total - older))
