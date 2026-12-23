import { bucketTitle, dayLabel } from '../../lib/chart/chartKit'
import { ratesOf, type Rates } from '../../lib/rates'
import { sum } from '../../lib/stats'

/** The rule that decided the health of a repository and its numbers: `branch` is missing when every branch was judged, `since` is when the workflow broke and `more` counts the other red ones. */
export type HealthReason = {
  rule: 'red' | 'failed_24h' | 'success_rate' | 'passing'
  branch?: string
  workflow?: string
  run_id?: number
  runs: number
  of?: number
  since?: string
  more?: number
}

/** How the histories of one overview are cut: equal slots from a round moment. */
export type HistoryWindow = { since: string; slot_s: number; slots: number }

/** The workflow that took the most run time, with the usual times of the older and the newer half of its runs. */
export type MainWorkflow = {
  workflow: string
  runs: number
  p50_s: number
  before_s?: number
  after_s?: number
}

/** What a repository did in each slot, oldest first; the slots before `from` had runs that are not held. */
export type RepoHistory = {
  from?: number
  finished: number[]
  failed: number[]
  p50_s: (number | null)[]
  main: MainWorkflow
}

/** What passed and what failed in all the slots together. */
export const ratesIn = (history: RepoHistory | undefined): Rates => {
  const failed = sum(history?.failed ?? [])
  return ratesOf(sum(history?.finished ?? []) - failed, failed)
}

const SLOWER_PCT = 10
const SLOWER_S = 10

export type Change = { pct: number; before: number; after: number }

/** How the newer runs of the main workflow compare with the older ones, null while there are too few to say. */
export const changeOf = (history: RepoHistory | undefined): Change | null => {
  const { before_s: before, after_s: after } = history?.main ?? {}
  if (!before || after === undefined) return null
  return { pct: ((after - before) / before) * 100, before, after }
}

/** Slower by a tenth and by ten seconds: less than that is the noise of a runner. */
export const isSlower = (history: RepoHistory | undefined): boolean => {
  const change = changeOf(history)
  return change !== null && change.pct >= SLOWER_PCT && change.after - change.before >= SLOWER_S
}

/** The histories of several repositories as one, slot by slot. */
export const joinHistories = (
  histories: readonly RepoHistory[],
  slots: number,
): { failed: number[]; passed: number[] } => {
  const at = (key: 'finished' | 'failed', i: number): number => sum(histories.map((h) => h[key][i] ?? 0))
  const each = Array.from({ length: slots }, (_, i) => i)
  const failed = each.map((i) => at('failed', i))
  return { failed, passed: each.map((i) => at('finished', i) - (failed[i] ?? 0)) }
}

export type SlotEdges = { from: number; to: number }

/** When a slot of the window starts and ends. */
export const slotEdges = (window: HistoryWindow, i: number): SlotEdges => {
  const size = window.slot_s * 1000
  const from = Date.parse(window.since) + i * size
  return { from, to: from + size }
}

const HOUR_S = 3600
const DAY_S = 24 * HOUR_S

const spans: readonly [seconds: number, one: string, many: string][] = [
  [7 * DAY_S, 'week', 'weeks'],
  [DAY_S, 'day', 'days'],
  [HOUR_S, 'hour', 'hours'],
  [60, 'minute', 'minutes'],
]

/** The length of a slot in words, for a column of small charts: "By day", "By 6 hours". */
export const slotLabel = (window: HistoryWindow | undefined): string => {
  const found = window && spans.find(([size]) => window.slot_s % size === 0)
  if (!found) return 'Over time'
  const n = window.slot_s / found[0]
  return n === 1 ? `By ${found[1]}` : `By ${n} ${found[2]}`
}

/** When a slot was, for a reader: the server cuts days at midnight UTC, so a day keeps its UTC name in every time zone. */
export const slotTitle = (window: HistoryWindow, i: number, zone: string): string => {
  const { from, to } = slotEdges(window, i)
  const size = window.slot_s
  if (size < DAY_S) return bucketTitle(from, to, size * 1000, zone)
  return size === DAY_S ? dayLabel(from, 'UTC') : `${dayLabel(from, 'UTC')} to ${dayLabel(to - 1, 'UTC')}`
}
