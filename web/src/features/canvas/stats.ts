import type { Conclusion, Finding, JobView, Saturation, Severity, Status, StepView } from '../../model/types'
import { jobDuration, stepDuration } from '../run/derive'
import { findingIdsOf, jobMetrics, stepMetrics, type MemKind, type Metrics } from './profile'
import type { GraphNode } from './types'

export const severityRank: Record<Severity, number> = { critical: 0, high: 1, medium: 2, low: 3, info: 4 }

export type NodeStats = {
  status: Status
  conclusion: Conclusion
  pct: number | null
  duration_s: number
  queue_s: number
  cpu_avg: number | null
  mem_peak_pct: number | null
  mem_pct: number | null
  mem_kind: MemKind
  saturation: Saturation
  disk_read: number
  disk_write: number
  sampled: boolean
  share: number | null
  findings: number
  top_severity: Severity | null
  count: number
  failed: number
  running: number
}

type One = Omit<NodeStats, 'findings' | 'top_severity' | 'count' | 'failed' | 'running' | 'share'>

const metricFields = (m: Metrics) => ({
  cpu_avg: m.cpu,
  mem_peak_pct: m.memPeakPct,
  mem_pct: m.mem,
  mem_kind: m.memKind,
  saturation: m.saturation,
  disk_read: m.diskRead,
  disk_write: m.diskWrite,
  sampled: m.sampled,
})

const one = (n: GraphNode, jobs: ReadonlyMap<number, JobView>, drift: number): One => {
  const job = n.job_ids.map((id) => jobs.get(id)).find((j) => j !== undefined)
  const metrics = metricFields(jobMetrics(job, n))
  if (!job)
    return {
      status: n.status,
      conclusion: n.conclusion ?? '',
      pct: n.pct,
      duration_s: n.duration_s,
      queue_s: n.queue_s,
      ...metrics,
    }
  return {
    status: job.status,
    conclusion: job.conclusion ?? '',
    pct: job.status === 'completed' ? 100 : (job.progress?.pct ?? null),
    duration_s: jobDuration(job, drift),
    queue_s: job.queue_s,
    ...metrics,
  }
}

const isFailure = (c: Conclusion): boolean => c === 'failure' || c === 'timed_out'

const mean = (xs: number[]): number | null => (xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : null)

const maxOf = (xs: number[]): number | null => (xs.length ? Math.max(...xs) : null)

const combined = (parts: One[]): { status: Status; conclusion: Conclusion } => {
  if (parts.some((p) => p.status === 'in_progress')) return { status: 'in_progress', conclusion: '' }
  if (parts.some((p) => p.status !== 'completed')) {
    const started = parts.some((p) => p.status === 'completed')
    return { status: started ? 'in_progress' : (parts[0]?.status ?? 'queued'), conclusion: '' }
  }
  if (parts.some((p) => isFailure(p.conclusion))) return { status: 'completed', conclusion: 'failure' }
  if (parts.some((p) => p.conclusion === 'cancelled')) return { status: 'completed', conclusion: 'cancelled' }
  if (parts.every((p) => p.conclusion === 'skipped')) return { status: 'completed', conclusion: 'skipped' }
  return { status: 'completed', conclusion: 'success' }
}

export const topSeverity = (fs: Finding[]): Severity | null =>
  fs.reduce<Severity | null>(
    (best, f) => (best === null || severityRank[f.severity] < severityRank[best] ? f.severity : best),
    null,
  )

const SATURATION_ORDER: Saturation[] = ['cpu', 'memory', 'io']

const worstSaturation = (parts: One[]): Saturation =>
  SATURATION_ORDER.find((sat) => parts.some((p) => p.saturation === sat)) ?? ''

const memOf = (parts: One[]): { mem_pct: number | null; mem_kind: MemKind } => {
  const avgs = parts.flatMap((p) => (p.mem_kind === 'avg' && p.mem_pct !== null ? [p.mem_pct] : []))
  if (avgs.length > 0 && avgs.length === parts.length) return { mem_pct: mean(avgs), mem_kind: 'avg' }
  return {
    mem_pct: maxOf(parts.flatMap((p) => (p.mem_peak_pct === null ? [] : [p.mem_peak_pct]))),
    mem_kind: 'peak',
  }
}

const shareOf = (duration: number, parent: number | null): number | null =>
  parent !== null && parent > 0 ? Math.min(100, (duration / parent) * 100) : null

export const statsOf = (
  members: GraphNode[],
  jobs: ReadonlyMap<number, JobView>,
  findings: Finding[],
  drift: number,
  wall: number | null = null,
): NodeStats => {
  const parts = members.map((m) => one(m, jobs, drift))
  const pcts = parts.map((p) => p.pct ?? 0)
  const { status, conclusion } = combined(parts)
  const duration = maxOf(parts.map((p) => p.duration_s)) ?? 0
  return {
    status,
    conclusion,
    pct: status === 'in_progress' ? (mean(pcts) ?? null) : status === 'completed' ? 100 : null,
    duration_s: duration,
    queue_s: maxOf(parts.map((p) => p.queue_s)) ?? 0,
    cpu_avg: mean(parts.flatMap((p) => (p.cpu_avg === null ? [] : [p.cpu_avg]))),
    mem_peak_pct: maxOf(parts.flatMap((p) => (p.mem_peak_pct === null ? [] : [p.mem_peak_pct]))),
    ...memOf(parts),
    saturation: worstSaturation(parts),
    disk_read: parts.reduce((n, p) => n + p.disk_read, 0),
    disk_write: parts.reduce((n, p) => n + p.disk_write, 0),
    sampled: parts.some((p) => p.sampled),
    share: shareOf(duration, wall),
    findings: findings.length,
    top_severity: topSeverity(findings),
    count: members.length,
    failed: parts.filter((p) => isFailure(p.conclusion)).length,
    running: parts.filter((p) => p.status === 'in_progress').length,
  }
}

export const statsOfStep = (
  step: StepView,
  drift: number,
  parent: number | null,
  findings: Finding[],
): NodeStats => {
  const m = stepMetrics(step)
  const duration = stepDuration(step, drift)
  const conclusion = step.conclusion ?? ''
  return {
    status: step.status,
    conclusion,
    pct:
      step.status === 'completed'
        ? 100
        : step.progress && step.progress.level !== 'indeterminate'
          ? step.progress.pct
          : null,
    duration_s: duration,
    queue_s: 0,
    ...metricFields(m),
    share: shareOf(duration, parent),
    findings: findings.length,
    top_severity: topSeverity(findings),
    count: 1,
    failed: isFailure(conclusion) ? 1 : 0,
    running: step.status === 'in_progress' ? 1 : 0,
  }
}

export const findingsForStep = (all: Finding[], job: JobView, step: StepView): Finding[] => {
  const ids = new Set(findingIdsOf(step))
  return all.filter((f) => ids.has(f.id) || (f.job_id === job.id && f.step === step.number))
}

const named = (target: string, name: string): boolean => target === name || target.startsWith(`${name} ·`)

export const findingsFor = (
  all: Finding[],
  members: GraphNode[],
  jobs: ReadonlyMap<number, JobView>,
  group?: string,
): Finding[] => {
  const ids = new Set(members.flatMap((m) => m.job_ids))
  const names = new Set<string>(group ? [group] : [])
  const jobNames = new Set<string>()
  for (const m of members) {
    names.add(m.label)
    if (m.matrix) names.add(`${m.matrix.group} · shard ${m.matrix.index}`)
    for (const id of m.job_ids) {
      const name = jobs.get(id)?.name
      if (name) jobNames.add(name)
    }
  }
  return all.filter(
    (f) =>
      (f.job_id !== undefined && ids.has(f.job_id)) ||
      [...names].some((n) => named(f.target, n)) ||
      (f.untrusted?.['job'] !== undefined && jobNames.has(f.untrusted['job'])),
  )
}
