import { sentence } from './sentence'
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

export const numberLabel: Record<RuleNumber, { label: string; unit: string; help: string }> = {
  duration_s: { label: 'Duration', unit: 'seconds', help: 'From its start to its end.' },
  queue_s: { label: 'Waiting time', unit: 'seconds', help: 'Of the job, before a machine takes it.' },
  pct_of_job: {
    label: 'Share of its job',
    unit: '%',
    help: 'Of the time the whole job takes. With it the rule looks at steps.',
  },
  cpu_p95: {
    label: 'CPU',
    unit: '%',
    help: 'At its busiest: the level it stays under for 95% of the time. The sampler has to record it.',
  },
  mem_peak_pct: { label: 'Memory', unit: '%', help: 'The most in use. The sampler has to record it.' },
}

const endings = {
  failure: 'Failed',
  timed_out: 'Timed out',
  cancelled: 'Cancelled',
  success: 'Succeeded',
  neutral: 'Neutral',
} as const

const isEnding = (v: string): v is keyof typeof endings => Object.hasOwn(endings, v)

/** How a job or a step ended, in words; several are joined. */
export const endingText = (conclusion: string): string =>
  conclusion
    .split(',')
    .map((c) => c.trim())
    .filter(Boolean)
    .map((c) => (isEnding(c) ? endings[c] : c.replaceAll('_', ' ')))
    .join(' or ')

/** The ends a rule can ask for, with the one it asks for already when that is another; a run never holds one that was skipped. */
export const endingOptions = (current: string): { value: string; text: string }[] => [
  { value: '', text: 'In any way' },
  ...[...new Set([...Object.keys(endings), ...(current ? [current] : [])])].map((value) => ({
    value,
    text: endingText(value),
  })),
]

export const severities = ['critical', 'high', 'medium', 'low', 'info'] as const

/** The name of a severity as a person reads it. */
export const severityText = sentence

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

/** The form of a new rule, with an id that is free. */
export const newRule = (taken: string[]): RuleDraft => ({ ...draftOf(undefined), id: freeId(taken) })

const plainBoxes = ['id', 'title', 'severity', 'action', 'job', 'step', 'conclusion'] as const

/** The condition on one number as the file writes it; empty when the box is. */
const written = ({ op, value }: { op: string; value: string }): string =>
  value.trim() === '' ? '' : op + value.trim()

/** The boxes of a rule that hold something else than the saved one. */
export const ruleChanges = (d: RuleDraft, was: RuleDraft): string[] => [
  ...plainBoxes.filter((box) => d[box].trim() !== was[box].trim()),
  ...ruleNumbers.filter((k) => written(d.numbers[k]) !== written(was.numbers[k])),
]

const ID = /^[A-Z][A-Za-z0-9_-]{1,31}$/

/** What is wrong with the boxes of a rule, before the server is asked. */
export const ruleMistakes = (d: RuleDraft, taken: readonly string[]): Record<string, string> => {
  const id = d.id.trim()
  const out: Record<string, string> = {}
  if (!ID.test(id)) out['id'] = 'A capital letter, then letters, digits, - or _, 2 to 32 in all.'
  else if (taken.includes(id)) out['id'] = 'Another rule has this id.'
  for (const k of ruleNumbers) {
    const value = d.numbers[k].value.trim()
    if (value !== '' && !Number.isFinite(Number(value))) out[k] = 'Type a number.'
  }
  return out
}

/** What a rule still needs before it can be saved. */
export const ruleLacks = (d: RuleDraft): string => {
  if (d.title.trim() === '') return 'Give the rule a name'
  return Object.keys(ruleOf(d).when).length === 0 ? 'Set at least one condition' : ''
}

/** The conditions of a rule in words, one for each that is set. */
export const ruleConditions = (spec: RuleSpec): { label: string; value: string; code?: true }[] => {
  const d = draftOf(spec)
  return [
    ...(d.job ? [{ label: 'Name of the job', value: d.job, code: true as const }] : []),
    ...(d.step ? [{ label: 'Name of the step', value: d.step, code: true as const }] : []),
    ...(d.conclusion ? [{ label: 'How it ended', value: endingText(d.conclusion) }] : []),
    ...ruleNumbers.flatMap((k) => {
      const { op, value } = d.numbers[k]
      if (value.trim() === '') return []
      const { label, unit } = numberLabel[k]
      return [{ label, value: `${compareLabel[op] ?? op} ${value.trim()}${unit === '%' ? '%' : ` ${unit}`}` }]
    }),
  ]
}

const fields: Record<string, string> = { step_name: 'step', job_name: 'job' }

const plainly = (message: string): string =>
  message.replace(/^\w+_name is not/, 'This is not').replace(': error parsing regexp: ', ': ')

/** The messages of the server under one path, by the box of the form they belong to. */
export const ruleErrors = (errors: Record<string, string>, prefix: string): Record<string, string> => {
  const out: Record<string, string> = {}
  for (const [path, message] of Object.entries(errors)) {
    if (path !== prefix && !path.startsWith(`${prefix}.`)) continue
    const field = path.slice(prefix.length + 1)
    out[fields[field] ?? (field || 'rule')] = plainly(message)
  }
  return out
}
