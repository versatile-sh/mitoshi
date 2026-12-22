import { approx, bytes, duration, metric, pct, ratio, usd } from '../../lib/format'
import type { Finding, Metric, Severity } from '../../model/types'

export const SEVERITY_RANK: Record<Severity, number> = { critical: 0, high: 1, medium: 2, low: 3, info: 4 }

export const byImpact = (a: Finding, b: Finding): number =>
  SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity] || (b.savings.seconds ?? 0) - (a.savings.seconds ?? 0)

const LABELS: Record<string, string> = {
  max: 'Slowest shard',
  max_s: 'Slowest shard',
  mean: 'Average shard',
  mean_s: 'Average shard',
  ideal_s: 'Even split',
  ratio: 'Slowest vs average',
  jobs: 'Jobs affected',
  cv: 'Spread between shards',
  setup_s: 'Setup time',
  job_s: 'Job time',
  share: 'Share of the job',
  step_s: 'Longest step',
  total_step_s: 'All copies together',
  duration_s: 'Job time',
  elapsed: 'Time so far',
  median: 'Usual time (median)',
  median_s: 'Usual time (median)',
  timeout_s: 'Timeout',
  billed_min: 'Billed minutes',
  cost: 'Cost',
  usd: 'Cost',
  budget: 'Budget',
  path_s: 'Critical path',
  wall_s: 'Run wall time',
  total: 'Total',
  total_s: 'Total',
  worst: 'Longest single wait',
  worst_s: 'Longest single wait',
  current_s: 'This run',
  delta_s: 'Change',
  delta_pct: 'Change',
  history_runs: 'Earlier runs compared',
  p: 'Chance it is noise',
  p_holm: 'Chance it is noise (adjusted)',
  samples: 'Runner samples',
  cpu_avg: 'CPU, average',
  cpu_p95: 'CPU, busiest 5% of the time',
  cores: 'CPU cores',
  hot_samples: 'Samples over the limit',
  psi_cpu: 'CPU wait pressure',
  psi_cpu_max: 'CPU wait pressure, peak',
  mem_peak_pct: 'Memory, peak',
  psi_memory_max: 'Memory wait pressure, peak',
  oom_kills: 'Out-of-memory kills',
  iowait_avg: 'Disk wait, average',
  psi_io_max: 'Disk wait pressure, peak',
  read: 'Data read',
  write: 'Data written',
}

const humanize = (key: string): string => {
  const words = key.replace(/_s$/, '').replace(/_/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

export const labelOf = (key: string): string => {
  if (key.startsWith('billed_min_')) return `Billed minutes, ${key.slice('billed_min_'.length)}`
  return LABELS[key] ?? humanize(key)
}

export const valueOf = (key: string, m: Metric): string => {
  if (key === 'cv' || key === 'share') return pct(m.v * 100)
  if (key === 'p' || key === 'p_holm') return m.v.toFixed(3)
  if (key === 'cores' || m.u === 'cores') return `${m.v}`
  return metric(m)
}

export const detailsOf = (f: Finding): { key: string; label: string; value: string }[] =>
  Object.entries(f.evidence ?? {}).map(([key, m]) => ({ key, label: labelOf(key), value: valueOf(key, m) }))

const first = (f: Finding, ...keys: string[]): Metric | null => {
  for (const k of keys) {
    const m = f.evidence?.[k]
    if (m && Number.isFinite(m.v)) return m
  }
  return null
}

const OS_NAMES: [RegExp, string][] = [
  [/macos|darwin/i, 'macOS'],
  [/windows|win-?(latest|20)/i, 'Windows'],
  [/ubuntu|linux/i, 'Linux'],
]

export const plainTitle = (f: Finding): string => {
  if (f.detector === 'PAR001') {
    const os = OS_NAMES.find(([re]) => re.test(f.target))?.[1]
    return `${os ?? f.target} shards are unbalanced`
  }
  const job = f.detector === 'REG001' ? f.untrusted?.['job'] : undefined
  if (job) {
    const step = f.untrusted?.['step']
    return `${f.title}: ${job}${step ? `, step ${step}` : ''}`
  }
  return f.title
}

export type Side = { label: string; v: number; u: string; text: string }

export type Compare = {
  now: Side
  ideal: Side
  scale: number
  verdict?: string
}

const side = (label: string, m: Metric): Side => ({ label, v: m.v, u: m.u, text: metric(m) })

const limit = (label: string, v: number): Side => ({ label, v, u: 'pct', text: pct(v) })

const pair = (
  nowLabel: string,
  now: Metric | null,
  idealLabel: string,
  ideal: Metric | null,
): Compare | null =>
  now && ideal && now.u === ideal.u
    ? { now: side(nowLabel, now), ideal: side(idealLabel, ideal), scale: Math.max(now.v, ideal.v) }
    : null

const against = (label: string, now: Metric | null, line: Side): Compare | null =>
  now && now.u === 'pct' ? { now: side(label, now), ideal: line, scale: 100 } : null

export const SHARD_TARGET = 1.25

export const compareOf = (f: Finding): Compare | null => {
  switch (f.detector) {
    case 'PAR001': {
      const now = first(f, 'max_s', 'max')
      const saved = f.savings.seconds
      const ideal =
        first(f, 'ideal_s') ??
        (now && saved && now.u === 's' && saved < now.v ? { v: now.v - saved, u: 's' } : null) ??
        first(f, 'mean_s', 'mean')
      const c = pair('Slowest shard', now, 'Even split', ideal)
      const share = first(f, 'ratio')
      return c && share
        ? { ...c, verdict: `${ratio(share.v)} the average, target ${ratio(SHARD_TARGET)} or less` }
        : c
    }
    case 'REL003': {
      const limitM = first(f, 'timeout_s')
      return limitM
        ? pair('Job time', first(f, 'duration_s', 'elapsed'), 'Timeout', limitM)
        : pair('Time so far', first(f, 'elapsed'), 'Usual time (median)', first(f, 'median'))
    }
    case 'REG001':
      return pair('This run', first(f, 'current_s'), 'Usual time (median)', first(f, 'median_s'))
    case 'SET001':
      return pair('Setup steps', first(f, 'setup_s'), 'Whole job', first(f, 'job_s'))
    case 'PAR005': {
      const now = first(f, 'total_s', 'total')
      const saved = f.savings.seconds
      const ideal =
        first(f, 'step_s') ??
        (now && saved && now.u === 's' && saved < now.v ? { v: now.v - saved, u: 's' } : null)
      return pair('All copies together', now, 'Built once', ideal)
    }
    case 'RES002':
      return against('CPU, busiest 5%', first(f, 'cpu_p95'), limit('Saturation line', 90))
    case 'RES003':
      return against('Memory, peak', first(f, 'mem_peak_pct'), limit('Saturation line', 90))
    case 'RES004':
      return against('Disk wait, average', first(f, 'iowait_avg'), limit('Saturation line', 20))
    case 'CST001':
      return pair('Cost so far', first(f, 'cost', 'usd'), 'Budget', first(f, 'budget'))
    default:
      return null
  }
}

export { approx }

export const savingOf = (f: Finding): string | null => {
  const s = f.savings.seconds
  const u = f.savings.usd
  if (s && u) return `saves ~${approx(s)} per run (${usd(u)})`
  if (s) return `saves ~${approx(s)} per run`
  if (u) return `saves ~${usd(u)} per run`
  return null
}

export const savingShort = (f: Finding): string | null => {
  const s = f.savings.seconds
  const u = f.savings.usd
  if (s) return `saves ~${approx(s)}`
  if (u) return `saves ~${usd(u)}`
  return null
}

export const sideText = (c: Side): string =>
  c.u === 's' ? duration(c.v) : c.u === 'usd' ? usd(c.v) : c.u === 'bytes' ? bytes(c.v) : c.text
