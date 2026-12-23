import type { TimeRange } from '../../app/range'
import type { Variables } from '../../app/variables'
import { getPrefs } from '../../lib/prefs'
import { remembered } from '../../lib/remembered'
import type { RunSummary } from '../../model/types'
import { bucketsFor, summarize, windowOf, type Summary } from '../trends/derive'
import { fleetBaseline } from './metrics'

const MINUTE = 60_000

/** The figures of a list of runs, worked out once for all panels that show it. */
export const summaryOf = remembered(summarize, () => '')

const framed = remembered(
  (runs: RunSummary[], time: TimeRange, isLive: boolean, now: number, zone: string) =>
    bucketsFor(runs, time, isLive, now, false, zone),
  (time, isLive, now, zone) => JSON.stringify([time, isLive, Math.floor(now / MINUTE), zone]),
)

/** The runs of a list in the buckets of the time range, worked out once a minute for all panels that show it. */
export const frameOf = (runs: RunSummary[], time: TimeRange, isLive: boolean, now: number) =>
  framed(runs, time, isLive, now, getPrefs().timezone)

type Question = { all: RunSummary[]; repos: string[]; vars: Variables; time: TimeRange; now: number }

/** The figures of the period before, for the list of runs that `useFleetRuns` answers this question with. */
export const baselineOf = remembered(
  (runs: RunSummary[], { all, repos, vars, time, now }: Question): Summary | null =>
    fleetBaseline(all, repos, vars, windowOf(time, now), summaryOf(runs)),
  () => '',
)
