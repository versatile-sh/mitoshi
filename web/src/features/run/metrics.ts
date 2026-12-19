import type { JobView, Saturation, StepView } from '../../model/types'
import { numOrNull } from '../../model/read'

const field = (o: object | undefined, key: string): unknown => (o ? Reflect.get(o, key) : undefined)

const saturationOf = (v: unknown): Saturation => (v === 'cpu' || v === 'memory' || v === 'io' ? v : '')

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

const UNSAMPLED: Metrics = {
  cpu: null,
  mem: null,
  memKind: 'peak',
  memPeakPct: null,
  memPeak: null,
  saturation: '',
  diskRead: 0,
  diskWrite: 0,
  sampled: false,
}

/** What the sampler measured for one step: its own fields first, then its footprint. */
export const stepMetrics = (s: StepView): Metrics => {
  const fp = s.footprint
  const cpu = numOrNull(field(s, 'cpu_avg')) ?? fp?.cpu_avg ?? null
  const avg = numOrNull(field(s, 'mem_avg_pct'))
  const peakPct = fp?.mem_peak_pct ?? null
  const mem = avg ?? peakPct
  const saturation = saturationOf(field(s, 'saturation')) || saturationOf(fp?.saturation)
  return {
    cpu,
    mem,
    memKind: avg === null ? 'peak' : 'avg',
    memPeakPct: peakPct,
    memPeak: numOrNull(field(s, 'mem_peak')) ?? fp?.mem_peak ?? null,
    saturation,
    diskRead: numOrNull(field(s, 'disk_read')) ?? numOrNull(field(fp, 'read_bytes')) ?? 0,
    diskWrite: numOrNull(field(s, 'disk_write')) ?? numOrNull(field(fp, 'write_bytes')) ?? 0,
    sampled: cpu !== null || mem !== null,
  }
}

const weightedMean = (parts: { v: number; w: number }[]): number | null => {
  const total = parts.reduce((n, p) => n + p.w, 0)
  return total > 0 ? parts.reduce((n, p) => n + p.v * p.w, 0) / total : null
}

/** The job's footprint, with memory as the step average weighted by duration when the steps report one. */
export const jobMetrics = (job: JobView): Metrics => {
  const fp = job.footprint
  if (!fp) return UNSAMPLED
  const steps = (job.step_views ?? []).map((s) => ({ s, m: stepMetrics(s) }))
  const avg = weightedMean(
    steps.flatMap(({ s, m }) => {
      const v = numOrNull(field(s, 'mem_avg_pct'))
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
    diskRead: stepRead || (numOrNull(field(fp, 'read_bytes')) ?? 0),
    diskWrite: stepWrite || (numOrNull(field(fp, 'write_bytes')) ?? 0),
    sampled: fp.samples > 0 || fp.cpu_avg > 0,
  }
}
