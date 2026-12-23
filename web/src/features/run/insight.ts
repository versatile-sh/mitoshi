import { approx, bytes, duration, metric, pct, ratio, usd } from '../../lib/format'
import { stepLabel } from '../../model/read'
import type { Analysis, Finding, Metric, Severity } from '../../model/types'
import { happenedOf } from '../insights/explain'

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
  step_s: 'Step time',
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
  path_s: 'Longest path',
  path_jobs: 'Jobs on the longest path',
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

/** The text with a capital at its start. */
export const sentence = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1)

const humanize = (key: string): string => sentence(key.replace(/_s$/, '').replace(/_/g, ' '))

export const labelOf = (key: string): string => {
  if (key.startsWith('billed_min_')) return `Billed minutes, ${key.slice('billed_min_'.length)}`
  return LABELS[key] ?? humanize(key)
}

const timesAsLong = (change: number): string | null => {
  const times = 1 + change / 100
  if (times < 1.95) return null
  if (times < 2.05) return 'twice as long'
  return `${times < 9.95 ? Number(times.toFixed(1)) : Math.round(times)} times as long`
}

/** How much longer than usual something took, from the change in percent: a share, and from about double on how many times as long. */
export const againstUsual = (change: number): string => {
  const times = timesAsLong(change)
  return times ? `${times} as usual` : `${pct(change)} longer than usual`
}

export const valueOf = (key: string, m: Metric): string => {
  if (key === 'delta_pct') return timesAsLong(m.v) ?? pct(m.v)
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

const LONG_SECONDS = /\b(\d{3,}(?:\.\d+)?) s\b/g

const ONE_OF_MANY = /\b1 (job|shard|sample|run|minute|time)s\b/g

/** A sentence of the analysis in the words of the page: 100 seconds or more as minutes, one job is a job, and no names of counters. */
export const readable = (text: string): string =>
  text
    .replace(LONG_SECONDS, (_, s: string) => duration(Number(s)))
    .replace(ONE_OF_MANY, '1 $1')
    .replace(/\bpsi_(\w+)/g, '$1 pressure')
    .replace(/ >= /g, ' at least ')

const FIGURE = /\$?\d+(?:[.,]\d+)*(?:h \d+m|m \d+s|s\b|[%×])?/g

const figuresOf = (text: string): string[] => text.match(FIGURE) ?? []

/** Whether a text brings a figure, or a sentence, that was not said yet. */
export const isNews = (text: string, said: string): boolean => {
  const figures = figuresOf(text)
  if (figures.length === 0) return !said.includes(text.replace(/\.$/, ''))
  const known = new Set(figuresOf(said))
  return figures.some((x) => !known.has(x))
}

const slowed = (f: Finding): { now: Metric; usual: Metric } | null => {
  const now = first(f, 'current_s')
  const usual = first(f, 'median_s')
  return f.detector === 'REG001' && now && usual ? { now, usual } : null
}

/** Where a finding is, in the words of the workflow: its job and step, the chain of jobs, the runners, or the whole run. The title of a slowdown says what took longer, so its place is what that is part of. */
export const placeOf = (f: Finding): string => {
  const said = f.untrusted ?? {}
  if (slowed(f) && said['job']) return said['step'] ? said['job'] : 'Whole job'
  if (said['path']) return said['path'].split(' > ').join(', then ')
  if (said['slowest_job']) return `Slowest: ${said['slowest_job']}`
  if (said['worst_job']) return `Longest wait: ${said['worst_job']}`
  const line = f.evidence?.['line']?.v
  const file = said['file'] ? `${said['file']}${line ? `:${line}` : ''}` : ''
  const inside = said['step'] ? stepLabel(said['step']).text : file || said['subject'] || ''
  const parts = [said['jobs'] || said['job'] || '', inside].filter(Boolean)
  if (parts.length) return parts.join(' · ')
  if (f.target === 'run') return 'Whole run'
  const label = /^runner:(.+)$/.exec(f.target)?.[1]
  return label ? `${label} runners` : f.target
}

/** One sentence on what happened: the message of a failure, else the words of the check. */
export const leadOf = (f: Finding): string => {
  const message = f.untrusted?.['message']
  if (message) return message
  const wall = f.evidence?.['wall_s']
  if (f.detector === 'PAR002' && f.evidence?.['jobs']?.v === 1 && wall)
    return `One job ran up to the end of the ${metric(wall)} run. Only this job decides when the run ends.`
  return readable(happenedOf(f))
}

export type Gap = { reason: string; checks: string[] }

/** What the analysis could not judge, one entry per reason. */
export const gapsOf = (
  skipped: Analysis['coverage']['skipped'],
  names: Readonly<Record<string, string>>,
): Gap[] => {
  const by = new Map<string, string[]>()
  for (const { id, reason } of skipped ?? []) by.set(reason, [...(by.get(reason) ?? []), names[id] ?? id])
  return Array.from(by, ([reason, checks]) => ({ reason, checks }))
}

const ranAs = (step: string): string => {
  const { text } = stepLabel(step)
  return step.trimStart().startsWith('Run ') && !text.startsWith('Run ') ? `Run ${text}` : text
}

/** What was found, without the place, for a row that says the place beside it; a slowdown says what took longer and both times. */
export const findingTitle = (f: Finding): string => {
  const slow = slowed(f)
  if (slow) {
    const { job, step } = f.untrusted ?? {}
    return `${step ? ranAs(step) : (job ?? 'It')} took ${metric(slow.now)}, usually ${metric(slow.usual)}`
  }
  if (f.detector !== 'PAR001') return readable(f.title)
  const os = OS_NAMES.find(([re]) => re.test(f.target))?.[1]
  if (os) return `${os} shards are unbalanced`
  return /shard/i.test(f.target) ? `${f.target} is unbalanced` : `${f.target} shards are unbalanced`
}

/** What was found and, for a step that took longer, in which job. */
export const plainTitle = (f: Finding): string => {
  const { job, step } = f.untrusted ?? {}
  return slowed(f) && job && step ? `${findingTitle(f)} (job ${job})` : findingTitle(f)
}

export type Side = { label: string; v: number; u: string; text: string }

/** A measured value and the one it is held against, on one scale. */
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
        : pair('Time so far', first(f, 'elapsed'), 'Usual time', first(f, 'median'))
    }
    case 'REG001':
      return pair('This run', first(f, 'current_s'), 'Usual time', first(f, 'median_s'))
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
