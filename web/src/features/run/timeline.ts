import type { JobView } from '../../model/types'
import { groupSpan, type Chart, type JobRow, type Span, type StepBar } from './chart'
import type { Lane } from './derive'
import { groupOpen, type Groups } from './groups'

type Base = { key: string; laneStart: boolean }

export type GroupEntry = Base & {
  type: 'group'
  lane: Lane
  open: boolean
  span: Span | null
  queue_s: number
  slowest_s: number
}

export type JobEntry = Base & {
  type: 'job'
  job: JobView
  row: JobRow
  nested: boolean
  expandable: boolean
  expanded: boolean
}

export type StepEntry = Base & { type: 'step'; job: JobView; bar: StepBar }

export type Entry = GroupEntry | JobEntry | StepEntry

export type EntryOptions = {
  groups: Groups
  selected: number | null
  steps: ReadonlySet<number>
}

export const groupKey = (lane: Lane): string => `g:${lane.key}`

export const jobKey = (id: number): string => `j:${id}`

export const stepKey = (job: number, step: number): string => `s:${job}:${step}`

/** The rows of the timeline in reading order: each lane, its group header when it is a matrix, its jobs, and the steps of the jobs the reader opened. */
export const entriesOf = (chart: Chart, lanes: readonly Lane[], opts: EntryOptions): Entry[] => {
  const out: Entry[] = []
  lanes.forEach((lane, index) => {
    let first = index > 0
    const lead = (): boolean => {
      const v = first
      first = false
      return v
    }
    const matrix = lane.jobs.length > 1
    if (matrix) {
      const rows = lane.jobs.flatMap((j) => chart.rows.get(j.id) ?? [])
      out.push({
        type: 'group',
        key: groupKey(lane),
        laneStart: lead(),
        lane,
        open: groupOpen(opts.groups, lane, opts.selected),
        span: groupSpan(chart, lane),
        queue_s: Math.max(0, ...rows.map((r) => r.queue_s)),
        slowest_s: Math.max(0, ...rows.map((r) => r.runTo - r.runFrom)),
      })
      if (!groupOpen(opts.groups, lane, opts.selected)) return
    }
    for (const job of lane.jobs) {
      const row = chart.rows.get(job.id)
      if (!row) continue
      const expandable = row.steps.length > 0
      const expanded = expandable && opts.steps.has(job.id)
      out.push({
        type: 'job',
        key: jobKey(job.id),
        laneStart: lead(),
        job,
        row,
        nested: matrix,
        expandable,
        expanded,
      })
      if (expanded)
        for (const bar of row.steps)
          out.push({ type: 'step', key: stepKey(job.id, bar.number), laneStart: false, job, bar })
    }
  })
  return out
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

export type ReadSide = 'after' | 'before' | 'over'

const ROOM = 0.38

/** Where a row's readout goes so it stays on the chart: right of the bar, left of it, or over its start for a bar that spans the axis. */
export const readSide = (from: number, to: number): ReadSide =>
  1 - to >= ROOM ? 'after' : from >= ROOM ? 'before' : 'over'
