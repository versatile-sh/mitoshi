import { ruleNumbers, type RuleNumber, type RuleSpec, type RuleWhen } from './types'

export const compares = ['>', '>=', '<', '<='] as const

export const compareLabel: Record<string, string> = {
  '>': 'above',
  '>=': 'at least',
  '<': 'below',
  '<=': 'at most',
  '==': 'exactly',
  '!=': 'other than',
}

export const numberLabel: Record<RuleNumber, { label: string; unit: string }> = {
  duration_s: { label: 'Time it takes', unit: 'seconds' },
  queue_s: { label: 'Wait for a runner', unit: 'seconds' },
  pct_of_job: { label: 'Share of its job', unit: '% (steps)' },
  cpu_p95: { label: 'CPU, 95th percentile', unit: '% (sampler)' },
  mem_peak_pct: { label: 'Peak memory', unit: '% (sampler)' },
}

export const conclusions = ['failure', 'timed_out', 'cancelled', 'success', 'skipped', 'neutral'] as const

export type RuleDraft = {
  id: string
  title: string
  severity: string
  action: string
  job: string
  step: string
  conclusion: string
  numbers: Record<RuleNumber, { op: string; value: string }>
}

const condition = /^(>=|<=|==|!=|>|<)\s*(.*)$/

const partsOf = (text: string | undefined): { op: string; value: string } => {
  const m = condition.exec(text ?? '')
  return { op: m?.[1] ?? '>', value: m?.[2] ?? '' }
}

/** The form of a rule, empty for a new one. */
export const draftOf = (r: RuleSpec | undefined): RuleDraft => ({
  id: r?.id ?? '',
  title: r?.title ?? '',
  severity: r?.severity ?? 'medium',
  action: r?.action ?? '',
  job: r?.when.job_name ?? '',
  step: r?.when.step_name ?? '',
  conclusion: r?.when.conclusion?.join(', ') ?? '',
  numbers: {
    duration_s: partsOf(r?.when.duration_s),
    pct_of_job: partsOf(r?.when.pct_of_job),
    queue_s: partsOf(r?.when.queue_s),
    cpu_p95: partsOf(r?.when.cpu_p95),
    mem_peak_pct: partsOf(r?.when.mem_peak_pct),
  },
})

/** The rule that the form describes; a box that is empty is no condition. */
export const ruleOf = (d: RuleDraft): RuleSpec => {
  const when: RuleWhen = {}
  if (d.job.trim()) when.job_name = d.job.trim()
  if (d.step.trim()) when.step_name = d.step.trim()
  const ends = d.conclusion
    .split(',')
    .map((c) => c.trim())
    .filter(Boolean)
  if (ends.length > 0) when.conclusion = ends
  for (const k of ruleNumbers) {
    const { op, value } = d.numbers[k]
    if (value.trim()) when[k] = op + value.trim()
  }
  const action = d.action.trim()
  return { id: d.id.trim(), title: d.title.trim(), severity: d.severity, when, ...(action ? { action } : {}) }
}

/** An id for a new rule that no rule has yet. */
export const freeId = (taken: string[]): string => {
  for (let n = 1; ; n++) {
    const id = `RULE${String(n).padStart(3, '0')}`
    if (!taken.includes(id)) return id
  }
}

const fields: Record<string, string> = { step_name: 'step', job_name: 'job' }

/** The messages of the server for one rule, by the box they belong to. */
export const ruleErrors = (errors: Record<string, string>, id: string): Record<string, string> => {
  const out: Record<string, string> = {}
  const prefix = `rules.${id}`
  for (const [path, message] of Object.entries(errors)) {
    if (path !== prefix && !path.startsWith(`${prefix}.`)) continue
    const field = path.slice(prefix.length + 1)
    out[fields[field] ?? (field || 'rule')] = message
  }
  return out
}
