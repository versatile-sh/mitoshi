import { duration } from '../../lib/format'
import type { Trend } from '../../model/types'

/** How long it took before, in words: the middle one of the earlier runs that passed, or the only one there was. Null without one. */
export const usualOf = (trend: Trend | null | undefined): string | null => {
  if (!trend || trend.n === 0) return null
  const took = duration(trend.p50_s).replaceAll(' ', '\u00a0')
  return trend.n === 1 ? `last time ${took}` : `usually ${took}`
}

/** Whether it took clearly longer than before. */
export const isSlower = (trend: Trend | null | undefined): boolean => trend?.verdict === 'worse'
