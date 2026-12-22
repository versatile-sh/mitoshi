import { DAY, HOUR, zoneOffset } from '../../lib/chart/chartKit'
import type { RunSummary } from '../../model/types'

/** The most runs the home reads of one repository; a list this long may have been cut off. */
export const HELD_PER_REPO = 50

const WEEK = 7 * DAY
const ENOUGH = 50
const THURSDAY = 3

export const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']

export const HOURS = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, '0')}:00`)

/** Runs started in each hour of each weekday over whole weeks, `values[weekday][hour]`, and the hour with most. */
export type Rhythm = {
  values: number[][]
  weeks: number
  runs: number
  busiest: { day: number; hour: number }
}

const timesOf = (runs: readonly RunSummary[]): number[] =>
  runs.map((r) => Date.parse(r.created_at)).filter(Number.isFinite)

const completeSince = (held: readonly RunSummary[]): number => {
  const byRepo = new Map<string, number[]>()
  for (const r of held) {
    const t = Date.parse(r.created_at)
    if (Number.isFinite(t)) byRepo.set(r.repo, [...(byRepo.get(r.repo) ?? []), t])
  }
  const cut = [...byRepo.values()].filter((times) => times.length >= HELD_PER_REPO)
  return Math.max(-Infinity, ...cut.map((times) => Math.min(...times)))
}

const slotOf = (t: number, zone: string): { day: number; hour: number } => {
  const wall = t + zoneOffset(t, zone)
  return { day: (Math.floor(wall / DAY) + THURSDAY) % 7, hour: Math.floor((wall % DAY) / HOUR) }
}

/** When runs start, hour by hour of the week, or null when it would say nothing: fewer than 50 runs, less than a whole week, or a week that is not complete because the list of a repository was cut off.
 * Only whole weeks up to `to` count, so no weekday is there more often than another. */
export const rhythmOf = (
  runs: readonly RunSummary[],
  held: readonly RunSummary[],
  span: { from: number; to: number },
  zone: string,
): Rhythm | null => {
  const from = Math.max(span.from, completeSince(held))
  const weeks = Math.floor((span.to - from) / WEEK)
  if (weeks < 1 || !Number.isFinite(weeks)) return null
  const start = span.to - weeks * WEEK
  const inside = timesOf(runs).filter((t) => t >= start && t <= span.to)
  if (inside.length < ENOUGH) return null
  const values = WEEKDAYS.map(() => HOURS.map(() => 0))
  let busiest = { day: 0, hour: 0 }
  for (const t of inside) {
    const { day, hour } = slotOf(t, zone)
    const row = values[day]!
    row[hour] = (row[hour] ?? 0) + 1
    if (row[hour] > (values[busiest.day]?.[busiest.hour] ?? 0)) busiest = { day, hour }
  }
  return { values, weeks, runs: inside.length, busiest }
}

/** Whether a range is long enough for a rhythm, before its runs are known. */
export const mayHaveRhythm = (span: { from: number; to: number }): boolean => span.to - span.from >= WEEK
