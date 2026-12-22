import type { TrendDay } from './types'

/** The size of a run on the newest day that has one; `grown` is the change in tests since the first such day, null when there is one day only. */
export type SuiteSize = { tests: number; specs: number; grown: number | null }

/** Reads the size of the suite and its growth from the daily trend, oldest day first; null when no day has a size. */
export const suiteSize = (days: readonly TrendDay[]): SuiteSize | null => {
  const sized = days.flatMap((d) =>
    d.tests === null || d.specs === null ? [] : [{ tests: d.tests, specs: d.specs }],
  )
  const [first] = sized
  const newest = sized.at(-1)
  if (!first || !newest) return null
  return { ...newest, grown: sized.length > 1 ? newest.tests - first.tests : null }
}

/** The growth with its sign, `+4` or `−2`; undefined when nothing changed or one day cannot tell. */
export const grownText = (size: SuiteSize): string | undefined =>
  size.grown ? `${size.grown > 0 ? '+' : '−'}${Math.abs(size.grown)}` : undefined
