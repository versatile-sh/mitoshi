import { isFailedConclusion } from '../../model/conclusion'
import { stepLabel } from '../../model/read'
import type { JobView } from '../../model/types'
import type { DeliveryKind, Failure, FailureKind } from './types'

const kindRank: Record<FailureKind, number> = {
  infra: 0,
  timeout: 1,
  build: 2,
  dependency: 3,
  permission: 4,
  test: 5,
  lint: 6,
  unknown: 7,
  cancelled: 8,
  gate: 9,
}

export const kindLabel: Record<FailureKind, string> = {
  test: 'Test',
  lint: 'Lint',
  build: 'Build',
  timeout: 'Timeout',
  cancelled: 'Cancelled',
  infra: 'Runner',
  dependency: 'Dependency',
  permission: 'Permission',
  unknown: 'Unknown',
  gate: 'Gate',
}

export const deliveryLabel: Record<DeliveryKind, string> = {
  webhook_failed: 'Webhook delivery failed',
  webhook_missing: 'Webhook never arrived',
  runner_offline: 'Runner offline',
  queued_too_long: 'Queued too long',
  rate_limited: 'GitHub rate limit',
}

const tierOf = (f: Failure): number => {
  if (f.kind === 'gate') return 3
  if (f.kind === 'cancelled') return 2
  return f.flaky ? 1 : 0
}

const impact = (f: Failure, critical: ReadonlySet<number>): number =>
  tierOf(f) * 100 + (critical.has(f.job_id) ? 0 : 20) + kindRank[f.kind]

/** Splits the failures into the ones that count and the ones of a quarantined test, which are shown apart. */
export const splitQuarantined = (
  failures: readonly Failure[],
): { active: Failure[]; quarantined: Failure[] } => ({
  active: failures.filter((f) => f.quarantined !== true),
  quarantined: failures.filter((f) => f.quarantined === true),
})

/** The jobs a failure was seen in, the one its log line belongs to first. */
export const jobsOf = (f: Failure): number[] => [...new Set([f.job_id, ...(f.job_ids ?? [])])]

const unexplained = (job: JobView): Failure => {
  const step = job.step_views?.find((s) => isFailedConclusion(s.conclusion))
  return {
    id: `job-${job.id}`,
    job_id: job.id,
    ...(step ? { step_number: step.number } : {}),
    kind: 'unknown',
    title: step ? `Step "${stepLabel(step.name).text}" failed` : 'Job failed',
    message: 'No cause was read from its log.',
    excerpt: null,
    hint: '',
  }
}

/** All that failed in a run, the best place to start first: what broke by itself, then flaky tests, cancelled jobs and gates; a failed job that no failure explains stands for itself. */
export const problemsOf = (failures: readonly Failure[], jobs: readonly JobView[]): Failure[] => {
  const told = new Set(failures.flatMap(jobsOf))
  const critical = new Set(jobs.filter((j) => j.critical).map((j) => j.id))
  const bare = jobs.filter((j) => isFailedConclusion(j.conclusion) && !told.has(j.id)).map(unexplained)
  return [...failures, ...bare].toSorted(
    (a, b) =>
      impact(a, critical) - impact(b, critical) ||
      a.job_id - b.job_id ||
      (a.log_line ?? 0) - (b.log_line ?? 0),
  )
}

type Place = {
  job?: number | undefined
  step?: number | undefined
  line?: number | undefined
  open?: string[] | undefined
}

/** The failure an address points at: the one it names, else the one at its place in the log of a job, else the first of that job. */
export const failureAt = (
  list: readonly Failure[],
  { open, job, step, line }: Place,
): Failure | undefined => {
  const named = list.find((f) => f.id === open?.[0])
  if (named || job === undefined) return named
  const own = list.filter((f) => jobsOf(f).includes(job))
  return (
    own.find((f) => line !== undefined && f.log_line === line) ??
    own.find((f) => step !== undefined && f.step_number === step) ??
    own[0]
  )
}

const SAID_BY_TITLE: ReadonlySet<FailureKind> = new Set(['unknown', 'cancelled', 'gate'])
const OUR_READERS: ReadonlySet<string> = new Set(['runner', 'shell', 'gate'])

/** What kind of failure it is and the tool that reported it, or nothing when the title says it. */
export const kindOfFailure = (f: Failure): string => {
  const kind = SAID_BY_TITLE.has(f.kind) ? '' : kindLabel[f.kind]
  const tool = f.tool && !OUR_READERS.has(f.tool) ? f.tool : ''
  return [kind, tool].filter(Boolean).join(', ')
}

const nameOf = (id: number, jobs: readonly JobView[]): string =>
  jobs.find((j) => j.id === id)?.name ?? `job ${id}`

/** The names of the jobs a failure was seen in: up to two of them, then how many more. */
export const jobNames = (f: Failure, jobs: readonly JobView[]): string => {
  const [first = 0, ...rest] = jobsOf(f)
  if (rest.length > 1) return `${nameOf(first, jobs)} and ${rest.length} more jobs`
  return [first, ...rest].map((id) => nameOf(id, jobs)).join(', ')
}

/** The step a failure happened in, or nothing when it is not known or the title names it. */
export const stepOf = (f: Failure, jobs: readonly JobView[]): string => {
  const step = jobs.find((j) => j.id === f.job_id)?.step_views?.find((s) => s.number === f.step_number)
  const name = step ? stepLabel(step.name).text : ''
  return f.title.includes(name) ? '' : name
}

const signal = /(--- FAIL|panic:|\bFAIL\b|\berror\b|\bError\b|✗|×)/

export const focusIndex = (f: Pick<Failure, 'file' | 'line'>, excerpt: readonly string[]): number => {
  if (f.file && f.line) {
    const base = f.file.split('/').at(-1) ?? f.file
    const at = excerpt.findIndex((l) => l.includes(`${base}:${f.line}`))
    if (at >= 0) return at
  }
  return excerpt.findIndex((l) => signal.test(l))
}

const MARKER = /^(?:##\[[a-z-]+\]|\[command\])/

export type Excerpt = { lines: string[]; focus: number }

const LEAD_IN = 3

/** At most `most` lines of the log around a failure without the marks of the runner, from just before the first one that says it failed. */
export const excerptOf = (f: Failure, most: number): Excerpt => {
  const all = f.excerpt ?? []
  const said = all.findIndex((l) => signal.test(l))
  const marked = said >= 0 ? said : focusIndex(f, all)
  const kept = all
    .map((l, i) => ({ text: l.replace(MARKER, ''), failed: i === marked }))
    .filter((l) => l.failed || l.text.trim() !== '')
  const at = Math.max(
    0,
    kept.findIndex((l) => l.failed),
  )
  const from = Math.max(0, Math.min(at - LEAD_IN, kept.length - most))
  const shown = kept.slice(from, from + most)
  return { lines: shown.map((l) => l.text), focus: shown.findIndex((l) => l.failed) }
}

export const locator = (f: Failure): string =>
  f.test ?? (f.file ? `${f.file}${f.line ? `:${f.line}` : ''}` : '')

export const failureMarkdown = (f: Failure): string =>
  [
    `**${kindLabel[f.kind]}${f.tool ? ` (${f.tool})` : ''}: ${f.title}**`,
    locator(f) ? `\`${locator(f)}\`` : '',
    f.message,
    f.excerpt?.length ? `\`\`\`\n${f.excerpt.join('\n')}\n\`\`\`` : '',
    f.hint ? `Hint: ${f.hint}` : '',
  ]
    .filter(Boolean)
    .join('\n\n')
