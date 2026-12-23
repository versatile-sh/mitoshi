import { duration, plural, usd } from '../../lib/format'
import type { Insight } from './types'

export type Impact = { value: string; unit: string; basis: string }

/** The yield of an insight as a figure with its unit, and the sentence that says what it is measured over. */
export const impactOf = (i: Insight): Impact => {
  if (i.perWeekS !== null && i.perWeekS > 0)
    return {
      value: duration(i.perWeekS),
      unit: 'a week',
      basis: `That is ${duration(i.perWeekS)}${i.perWeekUsd ? ` and ${usd(i.perWeekUsd)}` : ''} a week at the rate of the last ${i.basisDays > 1 ? `${i.basisDays} days` : 'day'}.`,
    }
  if (i.savingS > 0)
    return {
      value: duration(i.savingS),
      unit: `in ${plural(i.runs, 'run')}`,
      basis:
        i.basisDays > 0 && i.basisDays < 1
          ? 'Less than a day was observed, too short to tell a week.'
          : 'Seen in the selected range.',
    }
  return {
    value: '',
    unit: 'No estimate',
    basis: 'This check reports a risk, not a time you would win back.',
  }
}
