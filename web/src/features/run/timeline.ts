import type { JobView } from '../../model/types'
import type { Box } from './canvas/plan'
import { groupSpan, orderedLanes, type Chart, type JobRow, type StepBar } from './chart'
import type { Lane } from './derive'
import { groupOpen, type Groups } from './groups'

const ROW_LEAST = 24

const ROW_MOST = 40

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

export type EntryOptions = {
  groups: Groups
  selected: number | null
  steps: ReadonlySet<number>
}

export const groupKey = ({ key }: Pick<Lane, 'key'>): string => `g:${key}`

export const jobKey = (id: number): string => `j:${id}`

export const stepKey = (job: number, step: number): string => `s:${job}:${step}`

/** The rows of the timeline from top to bottom in time: a job, or a matrix with its jobs when it is open, and the steps of the jobs the reader opened. */
export const entriesOf = (chart: Chart, boxes: readonly Box[], opts: EntryOptions): Entry[] => {
  const names = new Map(boxes.flatMap((b) => b.legs.map((l) => [l.job.id, l.name] as const)))
  const lanes = boxes.map((b): Lane => ({ key: b.id, label: b.name, jobs: b.legs.map((l) => l.job) }))
  const entries: Entry[] = []
  for (const lane of orderedLanes(chart, lanes)) {
    const nested = lane.jobs.length > 1
    const rows = lane.jobs.flatMap((j) => chart.rows.get(j.id) ?? [])
    const open = groupOpen(opts.groups, lane, opts.selected)
    if (nested)
      entries.push({
        type: 'group',
        key: groupKey(lane),
        lane,
        open,
        span: groupSpan(chart, lane),
        rows,
        slowest_s: Math.max(0, ...rows.map((r) => r.runTo - r.runFrom)),
      })
    if (nested && !open) continue
    for (const row of rows) {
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

/** The key of the row the keyboard enters on: the remembered row while it is still drawn, else the selected job, else the first row. */
export const tabStopOf = (
  entries: readonly Entry[],
  remembered: string | null,
  selected: number | null,
): string | null => {
  if (remembered !== null && entries.some((e) => e.key === remembered)) return remembered
  const chosen = selected === null ? undefined : entries.find((e) => e.key === jobKey(selected))
  return (chosen ?? entries[0])?.key ?? null
}

/** How the jobs of a folded matrix share its row, each as a line of its own: the height of a line, the distance to the next, and what they need together. */
export const foldedLines = (jobs: number): { line: number; pitch: number; height: number } => {
  const [line, pitch] = jobs <= 8 ? [3, 5] : jobs <= 40 ? [2, 3] : [1, 1]
  return { line, pitch, height: jobs * pitch + 12 }
}

/** How high a plain row may be for all rows to fit in the room there is; `needs` is what each row takes at least, 0 for a plain one. */
export const rowHeight = (room: number, needs: readonly number[]): number => {
  let height = ROW_MOST
  while (height > ROW_LEAST && needs.reduce((sum, n) => sum + Math.max(height, n), 0) > room) height--
  return height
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
  const rowOf = new Map<number, number>()
  entries.forEach((e, i) => {
    if (e.type === 'job') rowOf.set(e.job.id, i)
    else if (e.type === 'group' && !e.open) for (const j of e.lane.jobs) rowOf.set(j.id, i)
  })
  const traceAt = (index: number): Trace => {
    const key = entries[index]?.key ?? ''
    const known = traces.get(key) ?? { lines: [], turns: [] }
    traces.set(key, known)
    return known
  }
  path.forEach((row, i) => {
    const here = rowOf.get(row.job.id)
    if (here === undefined) return
    const before = path[i - 1]
    const from = before ? Math.min(before.runTo, row.runFrom) : row.runFrom
    traceAt(here).lines.push({ from, to: row.runTo })
    const last = before && rowOf.get(before.job.id)
    if (!before || last === undefined || last === here) return
    const [top, bottom] = last < here ? [last, here] : [here, last]
    traceAt(top).turns.push({ at: before.runTo, part: 'below' })
    for (let k = top + 1; k < bottom; k++) traceAt(k).turns.push({ at: before.runTo, part: 'whole' })
    traceAt(bottom).turns.push({ at: before.runTo, part: 'above' })
  })
  return traces
}

/** The stretch of time a row is about, null when nothing of it ran or waited. */
export const stretchOf = (entry: Entry | undefined): Span | null => {
  if (!entry) return null
  if (entry.type === 'group') return entry.span
  if (entry.type === 'step') return { from: entry.bar.from, to: entry.bar.to }
  const { row } = entry
  if (row.kind === 'ran') return { from: row.runFrom, to: Math.max(row.runTo, row.etaTo) }
  return row.kind === 'waiting' ? { from: row.queueFrom, to: row.queueTo } : null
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
