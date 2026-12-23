import { isFailedConclusion } from '../../model/conclusion'
import { stepLabel } from '../../model/read'
import type { JobView } from '../../model/types'
import type { DeliveryKind, Failure, FailureKind } from './types'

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
  gate: 'Other jobs',
}

export const deliveryLabel: Record<DeliveryKind, string> = {
  webhook_failed: 'GitHub could not deliver an event',
  webhook_missing: 'An event of GitHub never arrived',
  runner_offline: 'A machine is offline',
  queued_too_long: 'A job waited too long',
  rate_limited: 'GitHub answered no more requests for a while',
}

/** True for a failure that stands by itself: no step and no job it needs had failed before it. */
export const isRoot = (f: Failure): boolean => f.kind !== 'gate' && !f.upstream?.length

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

/** All that failed in a run in the order of the server, the best place to start first. A failed job that no failure explains stands for itself, behind those that broke by themselves. */
export const problemsOf = (failures: readonly Failure[], jobs: readonly JobView[]): Failure[] => {
  const told = new Set(failures.flatMap(jobsOf))
  const bare = jobs.filter((j) => isFailedConclusion(j.conclusion) && !told.has(j.id)).map(unexplained)
  const rest = failures.findIndex((f) => f.kind === 'cancelled' || !isRoot(f))
  return failures.toSpliced(rest < 0 ? failures.length : rest, 0, ...bare)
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

/** What to do about a failure. Its hint speaks of an excerpt of the log: `lines` is what stands there for the reader. */
export const hintOf = (f: Pick<Failure, 'hint'>, lines: string): string =>
  f.hint.replace(/\bthe excerpt\b/g, lines)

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
const MOST_LINES = 12

const says = (line: string, f: Failure): boolean => f.message !== '' && line.includes(f.message)

/** The message of a failure, unless one of the log lines that stand under it says the same. */
export const messageOf = (f: Failure, below: readonly string[]): string =>
  below.some((l) => says(l, f)) ? '' : f.message

/** At most `most` lines of the log around a failure without the marks of the runner, from just before the first one that says it failed. Empty when they only repeat its message. */
export const excerptOf = (f: Failure, most = MOST_LINES): Excerpt => {
  const all = f.excerpt ?? []
  const [only = ''] = all
  if (all.length === 1 && f.message.includes(only.replace(MARKER, ''))) return { lines: [], focus: -1 }
  const told = all.findIndex((l) => says(l, f))
  const said = told >= 0 ? told : all.findIndex((l) => signal.test(l))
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
