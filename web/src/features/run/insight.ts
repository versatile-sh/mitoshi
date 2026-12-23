import { approx, bytes, duration, metric, pct, usd } from '../../lib/format'
import { stepLabel } from '../../model/read'
import type { Analysis, Finding, Metric, Severity } from '../../model/types'

export const SEVERITY_RANK: Record<Severity, number> = { critical: 0, high: 1, medium: 2, low: 3, info: 4 }

export const byImpact = (a: Finding, b: Finding): number =>
  SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity] || (b.savings.seconds ?? 0) - (a.savings.seconds ?? 0)

const LABELS: Record<string, string> = {
  max: 'Slowest part',
  max_s: 'Slowest part',
  mean: 'Average part',
  mean_s: 'Average part',
  ideal_s: 'Even split',
  ratio: 'Slowest vs average',
  jobs: 'Jobs affected',
  cv: 'Spread between the parts',
  setup_s: 'Setup time',
  job_s: 'Job time',
  share: 'Share of the job',
  step_s: 'Step time',
  total_step_s: 'All copies together',
  duration_s: 'Job time',
  elapsed: 'Time so far',
  median: 'Usual time',
  median_s: 'Usual time',
  timeout_s: 'Timeout',
  billed_min: 'Billed minutes',
  cost: 'Cost',
  usd: 'Cost',
  budget: 'Budget',
  path_s: 'Longest path',
  path_jobs: 'Jobs on the longest path',
  wall_s: 'Duration of the run',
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
  samples: 'Measurements',
  cpu_avg: 'CPU, average',
  cpu_p95: 'CPU at its busiest',
  cores: 'CPU cores',
  hot_samples: 'Measurements over the limit',
  hot_s: 'Longest stretch over the limit',
  psi_cpu: 'Work that waited for the CPU',
  psi_cpu_max: 'Work that waited for the CPU, at most',
  mem_peak_pct: 'Memory at its fullest',
  psi_memory_max: 'Work that waited for memory, at most',
  oom_kills: 'Out-of-memory kills',
  iowait_avg: 'Disk wait, average',
  psi_io_max: 'Work that waited for the disk, at most',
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

/** How much longer than another thing something took, from the change in percent: a share, and from about double on how many times as long. */
export const longerThan = (change: number, other: string): string => {
  const times = timesAsLong(change)
  return times ? `${times} as ${other}` : `${pct(change)} longer than ${other}`
}

export const againstUsual = (change: number): string => longerThan(change, 'usual')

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

const FIGURE = /\$?\d+(?:[.,]\d+)*(?:h \d+m|m \d+s|s\b|[%×])?/g

const figuresOf = (text: string): string[] => text.match(FIGURE) ?? []

/** Whether a text brings a figure, or a sentence, that was not said yet. */
export const isNews = (text: string, said: string): boolean => {
  const figures = figuresOf(text)
  if (figures.length === 0) return !said.includes(text.replace(/\.$/, ''))
  const known = new Set(figuresOf(said))
  return figures.some((x) => !known.has(x))
}

const isSlowdown = ({ detector, title }: Finding): boolean =>
  detector === 'REG001' && /^(?:Took|Takes) /.test(title)

/** Where a finding is, in the words of the workflow: its job and step, the chain of jobs, the runners, or the whole run. The title of a slowdown says what took longer, so its place is what that is part of. */
export const placeOf = (f: Finding): string => {
  const said = f.untrusted ?? {}
  if (isSlowdown(f) && said['job']) return said['step'] ? said['job'] : 'Whole job'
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

/** What happened, as far as `said` does not hold it already: the message of a failure, else the sentence of the check. */
export const leadOf = (f: Finding, said: string): string =>
  [f.untrusted?.['message'], f.happened].find((text) => text && isNews(text, said)) ?? ''

export type Gap = { reason: string; checks: string[] }

const SOURCES: Readonly<Record<string, string>> = {
  history: 'Earlier runs',
  samples: 'Measurements',
  diagnosis: 'Failures',
  vtc: 'Test reports',
  store: 'Storage',
}

/** What the analysis could not judge, one entry per reason. */
export const gapsOf = (
  skipped: Analysis['coverage']['skipped'],
  names: Readonly<Record<string, string>>,
): Gap[] => {
  const by = new Map<string, string[]>()
  for (const { id, reason } of skipped ?? [])
    by.set(reason, [...(by.get(reason) ?? []), names[id] ?? SOURCES[id] ?? id])
  return Array.from(by, ([reason, checks]) => ({ reason, checks }))
}

const ranAs = (step: string): string => {
  const { text } = stepLabel(step)
  return step.trimStart().startsWith('Run ') && !text.startsWith('Run ') ? `Run ${text}` : text
}

/** What was found, for a row that says the place beside it; a slowdown has what took longer in front. */
export const findingTitle = (f: Finding): string => {
  const { job, step } = f.untrusted ?? {}
  const what = step ? ranAs(step) : job
  return isSlowdown(f) && what ? `${what} ${f.title.charAt(0).toLowerCase()}${f.title.slice(1)}` : f.title
}

/** What was found and, for a step that took longer, in which job. */
export const plainTitle = (f: Finding): string => {
  const { job, step } = f.untrusted ?? {}
  return isSlowdown(f) && job && step ? `${findingTitle(f)} (job ${job})` : findingTitle(f)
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
      const c = pair('Slowest part', now, 'Even split', ideal)
      const share = first(f, 'ratio')
      const over = share ? longerThan((share.v - 1) * 100, 'the average part') : ''
      return c && over
        ? { ...c, verdict: `${over}; up to ${pct((SHARD_TARGET - 1) * 100)} longer counts as even` }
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
      return against('CPU at its busiest', first(f, 'cpu_p95'), limit('Healthy up to', 90))
    case 'RES003':
      return against('Memory at its fullest', first(f, 'mem_peak_pct'), limit('Healthy up to', 90))
    case 'RES004':
      return against('Disk wait, average', first(f, 'iowait_avg'), limit('Healthy up to', 20))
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
