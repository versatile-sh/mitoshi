import type { JobView } from '../../model/types'
import { FEW } from './canvas/fold'
import type { Box } from './canvas/plan'
import { groupSpan, orderedLanes, type Chart, type JobRow, type StepBar } from './chart'
import { isFailed, type Lane } from './derive'
import type { Groups } from './groups'

const ROW_MOST = 56

const PAD = 12

const STEP_SHARE = 0.7

const LETTER = 6.5

const BESIDE_NAME = 162

const BESIDE_COUNT = 22

const NEST = 12

type Base = { key: string }

/** A stretch of time in seconds from the start of the chart. */
export type Span = { from: number; to: number }

export type GroupEntry = Base & {
  type: 'group'
  lane: Lane
  open: boolean
  span: Span | null
  rows: JobRow[]
  failed: number
}

export type JobEntry = Base & {
  type: 'job'
  job: JobView
  row: JobRow
  name: string
  nested: boolean
  expandable: boolean
  expanded: boolean
}

export type StepEntry = Base & { type: 'step'; job: JobView; bar: StepBar; nested: boolean }

export type Entry = GroupEntry | JobEntry | StepEntry

export type EntryOptions = { groups: Groups; steps: ReadonlySet<number> }

export const groupKey = ({ key }: Pick<Lane, 'key'>): string => `g:${key}`

export const jobKey = (id: number): string => `j:${id}`

/** The width in pixels that the column of the names asks for: the longest name in full with a cache note and a time beside it, whether its matrix is open or not. */
export const widthOfNames = (boxes: readonly Box[]): number => {
  const widths = boxes.flatMap(({ name, legs }) => {
    const nest = legs.length > 1 ? NEST : 0
    return [
      ...(nest > 0 ? [name.length * LETTER + BESIDE_COUNT] : []),
      ...legs.map((l) => l.name.length * LETTER + nest),
    ]
  })
  return Math.ceil(BESIDE_NAME + widths.reduce((most, w) => Math.max(most, w), 0))
}

export const stepKey = (job: number, step: number): string => `s:${job}:${step}`

/** Whether so many jobs are a small matrix: it opens by itself when one of them fails, and its name has one line. */
export const isSmall = (jobs: number): boolean => jobs <= FEW

/** Whether a matrix shows all its jobs: the reader opened it, or it is small and one of them failed. */
export const laneOpen = (groups: Groups, lane: Lane): boolean =>
  !groups.shut.includes(lane.key) &&
  (groups.open.includes(lane.key) || (isSmall(lane.jobs.length) && lane.jobs.some(isFailed)))

/** The rows of the timeline from top to bottom in time: a job, or a matrix with its jobs when it is open, else with the first that failed when it is large; and the steps of the jobs the reader opened. */
export const entriesOf = (chart: Chart, boxes: readonly Box[], opts: EntryOptions): Entry[] => {
  const names = new Map(boxes.flatMap((b) => b.legs.map((l) => [l.job.id, l.name] as const)))
  const lanes = boxes.map((b): Lane => ({ key: b.id, label: b.name, jobs: b.legs.map((l) => l.job) }))
  const entries: Entry[] = []
  for (const lane of orderedLanes(chart, lanes)) {
    const nested = lane.jobs.length > 1
    const rows = lane.jobs.flatMap((j) => chart.rows.get(j.id) ?? [])
    const open = laneOpen(opts.groups, lane)
    const failed = nested ? rows.filter((r) => isFailed(r.job)) : []
    if (nested)
      entries.push({
        type: 'group',
        key: groupKey(lane),
        lane,
        open,
        span: groupSpan(chart, lane),
        rows,
        failed: failed.length,
      })
    for (const row of !nested || open ? rows : isSmall(rows.length) ? [] : failed.slice(0, FEW)) {
      const { job } = row
      const expandable = row.steps.length > 0
      const expanded = expandable && opts.steps.has(job.id)
      const name = names.get(job.id) ?? job.name
      entries.push({ type: 'job', key: jobKey(job.id), job, row, name, nested, expandable, expanded })
      if (!expanded) continue
      for (const bar of row.steps)
        entries.push({ type: 'step', key: stepKey(job.id, bar.number), job, bar, nested })
    }
  }
  return entries
}

/** The key of the row a job is in: its own, or that of the folded matrix that holds it. */
export const rowOf = (entries: readonly Entry[], job: number | null): string | null => {
  if (job === null) return null
  const own = entries.find((e) => e.key === jobKey(job))
  const around = entries.find((e) => e.type === 'group' && e.rows.some((r) => r.job.id === job))
  return (own ?? around)?.key ?? null
}

/** The key of the row the keyboard enters on: the remembered row while it is still drawn, else the one with the selected job, else the first. */
export const tabStopOf = (
  entries: readonly Entry[],
  remembered: string | null,
  selected: number | null,
): string | null =>
  remembered !== null && entries.some((e) => e.key === remembered)
    ? remembered
    : (rowOf(entries, selected) ?? entries[0]?.key ?? null)

/** How the jobs of a folded matrix share its row at the start, each as a line of its own: the free edge above and below, the height of a line, the distance to the next, and what they take together. */
export const foldedLines = (jobs: number): { edge: number; line: number; pitch: number; height: number } => {
  const [line, pitch] = isSmall(jobs) ? [3, 5] : jobs <= 40 ? [2, 3] : [1, 1]
  return { edge: PAD / 2, line, pitch, height: jobs * pitch + PAD }
}

/** The height a row needs at the start whatever the others have: that of the lines of a folded matrix, 0 for a plain row. */
export const needOf = (entry: Entry): number =>
  entry.type === 'group' && !entry.open ? foldedLines(entry.rows.length).height : 0

/** How high a plain row is at the start: as high as lets all rows fit in the height there is, but never lower than one that says all it has to. */
export const usualRow = (height: number, needs: readonly number[], least: number): number => {
  let row = Math.max(least, ROW_MOST)
  while (row > least && needs.reduce((sum, n) => sum + Math.max(row, n), 0) > height) row--
  return row
}

/** Where each row begins, counted in plain rows from the top, and at the end where the last one stops. */
export const topsOf = (entries: readonly Entry[], row: number): number[] => {
  const tops = [0]
  let at = 0
  for (const e of entries) {
    at += e.type === 'step' ? STEP_SHARE : Math.max(1, needOf(e) / row)
    tops.push(at)
  }
  return tops
}

/** The row at a height counted in plain rows, the first or the last one when it is beyond them. */
export const rowAt = (tops: readonly number[], height: number): number => {
  let low = 0
  let high = Math.max(0, tops.length - 2)
  while (low < high) {
    const middle = (low + high + 1) >> 1
    if ((tops[middle] ?? 0) <= height) low = middle
    else high = middle - 1
  }
  return low
}

/** The row after the last job of an open matrix, steps included. */
export const endOfGroup = (entries: readonly Entry[], group: number): number => {
  let end = group + 1
  for (let e = entries[end]; e && e.type !== 'group' && e.nested; e = entries[end]) end++
  return end
}

/** One job of the longest path: the row it is in, from when the job before it ended, and until when it ran. */
export type Stop = { row: number; from: number; to: number }

/** The longest path as the rows it goes through, job after job; none for a path of one job. */
export const stopsOf = (chart: Chart, entries: readonly Entry[]): Stop[] => {
  const path = [...chart.rows.values()]
    .filter((r) => r.critical && r.kind === 'ran')
    .toSorted((a, b) => a.runFrom - b.runFrom)
  if (path.length < 2) return []
  const places = new Map<number, number>()
  entries.forEach((e, i) => {
    if (e.type === 'job') places.set(e.job.id, i)
    else if (e.type === 'group' && !e.open) for (const j of e.lane.jobs) places.set(j.id, i)
  })
  return path.flatMap((job, i) => {
    const row = places.get(job.job.id)
    const before = path[i - 1]
    return row === undefined
      ? []
      : [{ row, from: before ? Math.min(before.runTo, job.runFrom) : job.runFrom, to: job.runTo }]
  })
}

/** The stretch of time in which a job ran, or waits; null when it did neither. */
export const stretchOfJob = (row: JobRow | undefined): Span | null => {
  if (row?.kind === 'ran') return { from: row.runFrom, to: Math.max(row.runTo, row.etaTo) }
  return row?.kind === 'waiting' ? { from: row.queueFrom, to: row.queueTo } : null
}

/** The stretch of time a row is about, null when nothing of it ran or waited. */
export const stretchOf = (entry: Entry | undefined): Span | null => {
  if (!entry) return null
  if (entry.type === 'group') return entry.span
  return entry.type === 'step' ? { from: entry.bar.from, to: entry.bar.to } : stretchOfJob(entry.row)
}

/** The row an arrow, Home or End goes to; undefined for any other key. */
export const rowTowards = (key: string, from: number, count: number): number | undefined => {
  switch (key) {
    case 'ArrowDown':
      return Math.min(count - 1, from + 1)
    case 'ArrowUp':
      return Math.max(0, from - 1)
    case 'Home':
      return 0
    case 'End':
      return count - 1
    default:
      return undefined
  }
}
