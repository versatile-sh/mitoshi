import type { JobView } from '../../model/types'
import type { Box } from './canvas/plan'
import { groupSpan, orderedLanes, type Chart, type JobRow, type StepBar } from './chart'
import { isFailed, type Lane } from './derive'
import type { Groups } from './groups'

const ROW_LEAST = 24

const ROW_MOST = 40

const FEW = 8

const MANY = 40

const PAD = 12

type Base = { key: string }

/** A stretch of time in seconds from the start of the chart. */
export type Span = { from: number; to: number }

export type GroupEntry = Base & {
  type: 'group'
  lane: Lane
  open: boolean
  span: Span | null
  rows: JobRow[]
  slowest_s: number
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
        slowest_s: Math.max(0, ...rows.map((r) => r.runTo - r.runFrom)),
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

/** How the jobs of a folded matrix share its row, each as a line of its own: the height of a line, the distance to the next, and what they need together; `most` is the height that the lines of very many jobs may take. */
export const foldedLines = (
  jobs: number,
  most = Number.POSITIVE_INFINITY,
): { line: number; pitch: number; height: number } => {
  const [line, pitch] = isSmall(jobs) ? [3, 5] : jobs <= MANY ? [2, 3] : [1, 1]
  const height = jobs > MANY ? Math.max(jobs / 2, Math.min(jobs, most)) : jobs * pitch
  return { line, pitch: height / jobs, height: height + PAD }
}

/** The sizes with which all rows fit in the room there is: how high a plain row may be, then how high the lines of a very large matrix. `folded` has the jobs of each folded matrix, 0 for a plain row. */
export const rowSizes = (room: number, folded: readonly number[]): { row: number; most: number } => {
  const whole = (row: number, most: number): number =>
    folded.reduce((sum, n) => sum + Math.max(row, n > 0 ? foldedLines(n, most).height : 0), 0)
  let row = ROW_MOST
  while (row > ROW_LEAST && whole(row, Number.POSITIVE_INFINITY) > room) row--
  let most = Math.max(MANY, ...folded)
  while (most > MANY && whole(row, most) > room) most -= 4
  return { row, most }
}

/** An upright of the longest path inside one row: it comes from the row above, goes to the one below, or crosses. */
export type Turn = { at: number; part: 'above' | 'below' | 'whole' }

/** What the longest path draws in one row: a line under each of its jobs, and the uprights that join them. */
export type Trace = { lines: Span[]; turns: Turn[] }

/** The longest path as marks in the rows, from the end of one of its jobs to the start of the next; none for a path of one job. */
export const tracesOf = (chart: Chart, entries: readonly Entry[]): ReadonlyMap<string, Trace> => {
  const traces = new Map<string, Trace>()
  const path = [...chart.rows.values()]
    .filter((r) => r.critical && r.kind === 'ran')
    .toSorted((a, b) => a.runFrom - b.runFrom)
  if (path.length < 2) return traces
  const places = new Map<number, number>()
  entries.forEach((e, i) => {
    if (e.type === 'job') places.set(e.job.id, i)
    else if (e.type === 'group' && !e.open) for (const j of e.lane.jobs) places.set(j.id, i)
  })
  const traceAt = (index: number): Trace => {
    const key = entries[index]?.key ?? ''
    const known = traces.get(key) ?? { lines: [], turns: [] }
    traces.set(key, known)
    return known
  }
  path.forEach((row, i) => {
    const here = places.get(row.job.id)
    if (here === undefined) return
    const before = path[i - 1]
    const from = before ? Math.min(before.runTo, row.runFrom) : row.runFrom
    traceAt(here).lines.push({ from, to: row.runTo })
    const last = before && places.get(before.job.id)
    if (!before || last === undefined || last === here) return
    const [top, bottom] = last < here ? [last, here] : [here, last]
    traceAt(top).turns.push({ at: before.runTo, part: 'below' })
    for (let k = top + 1; k < bottom; k++) traceAt(k).turns.push({ at: before.runTo, part: 'whole' })
    traceAt(bottom).turns.push({ at: before.runTo, part: 'above' })
  })
  return traces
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
