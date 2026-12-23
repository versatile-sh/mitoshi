import { isFailedItem, isPassedItem } from '../model/conclusion'
import { count, plural } from './format'

/** How many runs passed and failed, how many that is together, and the two shares of it in percent; a share is null when no run did either. */
export type Rates = {
  passed: number
  failed: number
  of: number
  passedPct: number | null
  failedPct: number | null
}

/** The one success rate and the one failure rate: shares of what passed or failed. What was cancelled or skipped never counts. */
export const ratesOf = (passed: number, failed: number): Rates => {
  const of = passed + failed
  const share = (n: number): number | null => (of === 0 ? null : (100 * n) / of)
  return { passed, failed, of, passedPct: share(passed), failedPct: share(failed) }
}

/** `ratesOf` for a set of runs in any state. */
export const ratesOver = (runs: Parameters<typeof isPassedItem>[0][]): Rates =>
  ratesOf(runs.filter(isPassedItem).length, runs.filter(isFailedItem).length)

const NONE = 'No run passed or failed'

/** What stands under such a rate: `26 of 39 runs`. */
export const outOf = (n: number, { of }: Pick<Rates, 'of'>): string =>
  of === 0 ? NONE : `${count(n)} of ${plural(of, 'run')}`

/** What stands under a failure rate: `26 of 39 runs failed`. */
export const failedOf = ({ failed, of }: Pick<Rates, 'failed' | 'of'>): string =>
  of === 0 ? NONE : `${outOf(failed, { of })} failed`

const FEW = 5

/** So few runs that a share of them says nothing yet: a list shows their count in its place. */
export const isFew = ({ of }: Pick<Rates, 'of'>): boolean => of < FEW

/** What a failure rate counts, for the words behind every figure that shows one. */
export const RATE_COUNTS =
  'Runs that failed or timed out, out of those that passed or failed. Cancelled and skipped runs do not count.'
