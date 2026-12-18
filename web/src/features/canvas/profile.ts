import type { Conclusion, JobView, Saturation, Status, StepView } from '../../model/types'
import type { GraphNode, ProcRow, StepProfile, TaskKind, TaskRow } from './types'

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const field = (o: object | undefined, key: string): unknown => (o ? Reflect.get(o, key) : undefined)

const num = (v: unknown): number | null => (typeof v === 'number' && Number.isFinite(v) ? v : null)

const text = (v: unknown): string => (typeof v === 'string' ? v : '')

const saturationOf = (v: unknown): Saturation => (v === 'cpu' || v === 'memory' || v === 'io' ? v : '')

const isTaskKind = (v: unknown): v is TaskKind => v === 'package' || v === 'test' || v === 'target'

const procOf = (v: unknown): ProcRow | null => {
  if (!isRecord(v)) return null
  const name = text(v['name'])
  const cpu = num(v['cpu_s'])
  if (!name || cpu === null) return null
  return {
    name,
    cmd_short: text(v['cmd_short']),
    cpu_s: cpu,
    cpu_share_pct: num(v['cpu_share_pct']) ?? 0,
    rss_peak: num(v['rss_peak']) ?? 0,
    io_read: num(v['io_read']) ?? 0,
    io_write: num(v['io_write']) ?? 0,
  }
}

const taskOf = (v: unknown): TaskRow | null => {
  if (!isRecord(v)) return null
  const name = text(v['name'])
  const duration = num(v['duration_s'])
  const kind = v['kind']
  if (!name || duration === null || !isTaskKind(kind)) return null
  return { name, kind, duration_s: duration, status: text(v['status']) }
}

const rows = <T>(v: unknown, read: (x: unknown) => T | null): T[] =>
  Array.isArray(v) ? v.flatMap((x: unknown) => read(x) ?? []) : []

export const profileOf = (step: StepView): StepProfile | null => {
  const raw = field(step, 'profile')
  if (!isRecord(raw)) return null
  const procs = rows(raw['procs'], procOf).toSorted((a, b) => b.cpu_s - a.cpu_s)
  const tasks = rows(raw['tasks'], taskOf).toSorted((a, b) => b.duration_s - a.duration_s)
  return procs.length || tasks.length ? { procs, tasks } : null
}

export const findingIdsOf = (step: StepView): string[] => {
  const raw = field(step, 'findings')
  return Array.isArray(raw) ? raw.filter((x): x is string => typeof x === 'string') : []
}

export type MemKind = 'avg' | 'peak'

export type Metrics = {
  cpu: number | null
  mem: number | null
  memKind: MemKind
  memPeakPct: number | null
  memPeak: number | null
  saturation: Saturation
  diskRead: number
  diskWrite: number
  sampled: boolean
}

export const stepMetrics = (s: StepView): Metrics => {
  const fp = s.footprint
  const cpu = num(field(s, 'cpu_avg')) ?? fp?.cpu_avg ?? null
  const avg = num(field(s, 'mem_avg_pct'))
  const peakPct = fp?.mem_peak_pct ?? null
  const mem = avg ?? peakPct
  const saturation = saturationOf(field(s, 'saturation')) || saturationOf(fp?.saturation)
  return {
    cpu,
    mem,
    memKind: avg === null ? 'peak' : 'avg',
    memPeakPct: peakPct,
    memPeak: num(field(s, 'mem_peak')) ?? fp?.mem_peak ?? null,
    saturation,
    diskRead: num(field(s, 'disk_read')) ?? num(field(fp, 'read_bytes')) ?? 0,
    diskWrite: num(field(s, 'disk_write')) ?? num(field(fp, 'write_bytes')) ?? 0,
    sampled: cpu !== null || mem !== null,
  }
}

const weightedMean = (parts: { v: number; w: number }[]): number | null => {
  const total = parts.reduce((n, p) => n + p.w, 0)
  return total > 0 ? parts.reduce((n, p) => n + p.v * p.w, 0) / total : null
}

export const jobMetrics = (job: JobView | undefined, node: GraphNode): Metrics => {
  const fp = job?.footprint
  if (!job || !fp)
    return {
      cpu: node.cpu_avg,
      mem: node.mem_peak_pct,
      memKind: 'peak',
      memPeakPct: node.mem_peak_pct,
      memPeak: null,
      saturation: '',
      diskRead: 0,
      diskWrite: 0,
      sampled: node.cpu_avg !== null || node.mem_peak_pct !== null,
    }
  const steps = (job.step_views ?? []).map((s) => ({ s, m: stepMetrics(s) }))
  const avg = weightedMean(
    steps.flatMap(({ s, m }) => {
      const v = num(field(s, 'mem_avg_pct'))
      return v === null || !m.sampled ? [] : [{ v, w: Math.max(s.duration_s, 0.5) }]
    }),
  )
  const stepRead = steps.reduce((n, x) => n + x.m.diskRead, 0)
  const stepWrite = steps.reduce((n, x) => n + x.m.diskWrite, 0)
  return {
    cpu: fp.cpu_avg,
    mem: avg ?? fp.mem_peak_pct,
    memKind: avg === null ? 'peak' : 'avg',
    memPeakPct: fp.mem_peak_pct,
    memPeak: fp.mem_peak,
    saturation: saturationOf(fp.saturation),
    diskRead: stepRead || (num(field(fp, 'read_bytes')) ?? 0),
    diskWrite: stepWrite || (num(field(fp, 'write_bytes')) ?? 0),
    sampled: fp.samples > 0 || fp.cpu_avg > 0,
  }
}

export type StatusPair = { status: Status; conclusion: Conclusion }

export const taskStatus = (t: TaskRow): StatusPair => {
  if (t.status === 'running') return { status: 'in_progress', conclusion: '' }
  if (t.status === 'pending' || t.status === 'queued') return { status: 'queued', conclusion: '' }
  const c: Conclusion =
    t.status === 'success' ||
    t.status === 'failure' ||
    t.status === 'cancelled' ||
    t.status === 'skipped' ||
    t.status === 'timed_out'
      ? t.status
      : ''
  return { status: 'completed', conclusion: c }
}

export const PROFILE_HEAD = 44
export const PROFILE_ROW = 26
export const PROFILE_BAR = 32
export const PROFILE_FOOT = 30
export const PROFILE_PAD = 12
export const TASK_CAP = 8
export const PROC_CAP = 6

export const profileHeight = (p: StepProfile): number => {
  const tasks = Math.min(TASK_CAP, p.tasks.length) * PROFILE_ROW
  const procs = p.procs.length ? PROFILE_BAR + Math.min(PROC_CAP, p.procs.length) * PROFILE_ROW : 0
  return PROFILE_PAD * 2 + PROFILE_HEAD + Math.max(tasks, procs) + PROFILE_FOOT
}

export type ProfileTab = 'tasks' | 'procs'

export const tabOf = (p: StepProfile, pref: ProfileTab): ProfileTab => {
  if (pref === 'tasks') return p.tasks.length ? 'tasks' : 'procs'
  return p.procs.length ? 'procs' : 'tasks'
}
