import { duration, plural } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import type { PrContext, PrDetail } from './types'

/** How many recent successful runs of a workflow on the base branch make its baseline. */
export const BASE_SAMPLES = 10

const median = (values: number[]): number | null => {
  if (values.length === 0) return null
  const sorted = values.toSorted((a, b) => a - b)
  const mid = Math.floor(sorted.length / 2)
  return sorted.length % 2 === 1 ? (sorted[mid] ?? null) : ((sorted[mid - 1] ?? 0) + (sorted[mid] ?? 0)) / 2
}

const stamp = (iso: string): number => {
  const t = Date.parse(iso)
  return Number.isFinite(t) ? t : 0
}

const key = (workflow: string): string => workflow.toLowerCase()

export type WorkflowDelta = {
  run: number
  workflow: string
  head_s: number
  base_s: number
  pct: number
  samples: number
}

export type BaseDelta = {
  base: string
  head_s: number
  base_s: number
  pct: number
  workflows: WorkflowDelta[]
  cost: { head: number; base: number; pct: number } | null
}

const pctOf = (head: number, base: number): number => (base > 0 ? ((head - base) / base) * 100 : 0)

const baseRuns = (runs: RunSummary[], base: string): Map<string, RunSummary[]> => {
  const out = new Map<string, RunSummary[]>()
  for (const r of runs.toSorted((a, b) => stamp(b.created_at) - stamp(a.created_at))) {
    if (r.branch !== base || r.status !== 'completed' || r.conclusion !== 'success' || r.duration_s <= 0)
      continue
    const list = out.get(key(r.workflow)) ?? []
    if (list.length < BASE_SAMPLES) list.push(r)
    out.set(key(r.workflow), list)
  }
  return out
}

/** The comparison of one workflow with the base branch, in words for its tip. */
export const againstBase = (d: WorkflowDelta, base: string): string =>
  `${duration(d.head_s)} here against ${duration(d.base_s)}, the usual time of ${plural(d.samples, 'successful run')} of ${d.workflow} on ${base}`

/** The duration and cost of the pull request's successful runs against what the same workflows usually take and cost on its base branch, or null when no workflow has a baseline. */
export const baseDelta = (detail: PrDetail, runs: RunSummary[]): BaseDelta | null => {
  const base = baseRuns(runs, detail.pr.base)
  const head = detail.runs.filter(
    (r) => r.status === 'completed' && r.conclusion === 'success' && r.duration_s > 0,
  )
  const workflows: WorkflowDelta[] = []
  let headCost = 0
  let baseCost = 0
  let costed = true
  for (const r of head) {
    const samples = base.get(key(r.workflow)) ?? []
    const mid = median(samples.map((s) => s.duration_s))
    if (mid === null) continue
    workflows.push({
      run: r.id,
      workflow: r.workflow,
      head_s: r.duration_s,
      base_s: mid,
      pct: pctOf(r.duration_s, mid),
      samples: samples.length,
    })
    const costs = samples.map((s) => s.cost_usd).filter((c): c is number => typeof c === 'number')
    const midCost = median(costs)
    if (typeof r.cost_usd === 'number' && midCost !== null) {
      headCost += r.cost_usd
      baseCost += midCost
    } else costed = false
  }
  if (workflows.length === 0) return null
  const head_s = workflows.reduce((s, w) => s + w.head_s, 0)
  const base_s = workflows.reduce((s, w) => s + w.base_s, 0)
  return {
    base: detail.pr.base,
    head_s,
    base_s,
    pct: pctOf(head_s, base_s),
    workflows,
    cost: costed && baseCost > 0 ? { head: headCost, base: baseCost, pct: pctOf(headCost, baseCost) } : null,
  }
}

/** When every check on the head commit had passed, from the checks' completion times or else the runs' ends; null while it is not green. */
export const greenAt = (detail: PrDetail): number | null => {
  if (detail.pr.checks.state !== 'success' || detail.pr.checks.total === 0) return null
  const ends = detail.checks.map((c) => (c.completed_at ? stamp(c.completed_at) : 0)).filter((t) => t > 0)
  if (ends.length > 0) return Math.max(...ends)
  const runs = detail.runs
    .filter((r) => r.status === 'completed')
    .map((r) => stamp(r.created_at) + r.duration_s * 1000)
  return runs.length > 0 ? Math.max(...runs) : null
}

/** Seconds from opening the pull request to its head commit turning green, or null when either is unknown or out of order. */
export const openToGreen = (detail: PrDetail, createdAt: string | undefined): number | null => {
  const green = greenAt(detail)
  const opened = createdAt ? stamp(createdAt) : 0
  if (green === null || opened === 0 || green < opened) return null
  return Math.round((green - opened) / 1000)
}

/** How long a pull request has been on its way to green: `over` once every check had passed. Null when it ended without that, `reading` while nobody knows when it was opened. */
export type ToGreen = { seconds: number; over: boolean } | 'reading' | null

/** The time from the opening of a pull request until every check of its latest commit had passed, or until now while it is open and not green. */
export const toGreen = (data: PrDetail, context: PrContext | undefined, now: number): ToGreen => {
  if (context === undefined) return 'reading'
  const seconds = openToGreen(data, context.created_at)
  if (seconds !== null) return { seconds, over: true }
  const opened = Date.parse(context.created_at ?? '')
  return data.pr.state === 'open' && opened <= now
    ? { seconds: Math.round((now - opened) / 1000), over: false }
    : null
}
