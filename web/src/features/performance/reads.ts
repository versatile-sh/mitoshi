import { PENDING_POLL_MS } from '../../api/api'
import { exact } from '../../lib/chart/forms/exact'
import { plural } from '../../lib/format'
import { UNREAD } from '../../lib/problem'
import { asRecord, num, str } from '../../model/read'

/** How much of what a page needs GitHub has given so far, counted in repositories. */
export type Reads = {
  repositories: number
  read: number
  pending: number
  unavailable: number
  skipped: number
  reason: string
  /** In how many seconds the server tries again what could not be read; 0 where another try would end the same. */
  retryAfterS: number
}

/** The runs whose jobs were read, out of those of the window. */
export type Sampled = {
  considered: number
  analysed: number
  failed: number
  truncated: boolean
  pending: number
}

export const readReads = (v: unknown): Reads => {
  const r = asRecord(v)
  return {
    repositories: num(r.repositories),
    read: num(r.read),
    pending: num(r.pending),
    unavailable: num(r.unavailable),
    skipped: num(r.skipped),
    reason: str(r.reason),
    retryAfterS: num(r.retry_after_s),
  }
}

export const readSampled = (v: unknown): Sampled => {
  const r = asRecord(v)
  return {
    considered: num(r.runs_considered),
    analysed: num(r.runs_analysed),
    failed: num(r.runs_failed),
    truncated: r.truncated === true,
    pending: num(r.pending),
  }
}

/** What a verdict rests on: how many things were looked at, what to say instead when there were none, and in a sentence which part is missing; `unread` when there is something that nobody could read, so that a wider range says no more. */
export type Seen = { count: number; unknown: string; missing?: string; unread?: boolean }

/** The title and the sentence of a panel that lists nothing. Nothing is called good or absent before something was looked at, and what is missing stands behind the verdict. */
export const verdict = (title: string, why: string, seen: Seen): { title: string; why: string } => ({
  title: seen.count > 0 ? title : seen.unknown,
  why: [why, seen.missing].filter(Boolean).join(' '),
})

const count = (n: number): string => exact('count', n)

const repositories = (n: number): string => plural(n, 'repository', 'repositories')

const unreadTitle = (r: Reads): string => `${repositories(r.unavailable)} could not be read`

/** What is missing from the history a page was counted from, in plain sentences; empty when every repository was read. */
export const readsLine = (r: Reads): string => {
  const parts: string[] = []
  if (r.pending > 0) parts.push(`${repositories(r.pending)} still loading.`)
  if (r.unavailable > 0) parts.push(`${unreadTitle(r)}${r.reason ? `: ${r.reason.replace(/\.$/, '')}` : ''}.`)
  if (r.skipped > 0) parts.push(`${repositories(r.skipped)} past the limit of one page were left out.`)
  return parts.join(' ')
}

/** What a verdict about the jobs of the runs rests on. */
export const seenJobs = (s: Sampled, ...missing: string[]): Seen => ({
  count: s.analysed,
  unknown: s.considered === 0 ? 'No finished run in this range' : 'Nothing to say before the jobs are read',
  missing: [s.analysed < s.considered ? sampledLine(s) : '', ...missing].filter(Boolean).join(' '),
  unread: s.considered > 0 && s.analysed === 0,
})

/** How many runs the times and the prices were read from, in one sentence; empty when no run was found. */
export const sampledLine = (s: Sampled): string => {
  if (s.considered === 0) return ''
  const loading = s.pending > 0 ? `, ${count(s.pending)} still loading` : ''
  const failed = s.failed > 0 ? `, ${count(s.failed)} could not be read` : ''
  if (s.failed >= s.considered) return `None of the ${count(s.considered)} runs could be read.`
  if (s.analysed === 0) return `None of the ${count(s.considered)} runs was read yet${loading}${failed}.`
  return s.analysed >= s.considered
    ? `The jobs of all ${count(s.considered)} runs were read${loading}${failed}.`
    : `The jobs of ${count(s.analysed)} of ${count(s.considered)} runs were read${loading}${failed}. The others count like the read runs of their workflow.`
}

/** The time before which some runs of the window are not known, as a sentence, or an empty string. */
export const partialLine = (before: string | null, at: (iso: string) => string): string =>
  before ? `Runs before ${at(before)} are not all known, so the window starts there for the comparison.` : ''

/** How long a page waits until it asks again, in milliseconds: shortly while something is on its way, later for what could not be read, 0 for never. */
export const askAgainIn = (pending: number, reads: readonly (Reads | undefined)[]): number => {
  if (pending > 0) return PENDING_POLL_MS
  const waits = reads.flatMap((r) => (r && r.retryAfterS > 0 ? [r.retryAfterS * 1000] : []))
  return waits.length > 0 ? Math.min(...waits) : 0
}

type Asked = { data?: object | undefined; isLoading: boolean }

type AnswerOf<R extends Asked> = NonNullable<R['data']>

type Unread = { status: 0; data: Record<string, unknown>; from: object }

const failures = new WeakMap<object, Unread>()

const unreadOf = (from: object, r: Reads): Unread => {
  const known = failures.get(from)
  if (known) return known
  const data = {
    code: UNREAD,
    title: unreadTitle(r),
    detail: r.reason,
    ...(r.retryAfterS > 0 ? { retry_after_s: r.retryAfterS } : {}),
  }
  const failure: Unread = { status: 0, data, from }
  failures.set(from, failure)
  return failure
}

/** Takes an answer that holds nothing for what it is, so that a page never says "none" before it knows: still on its way while GitHub has not given it, as `blank` says, and failed where a part could not be read, for which `unread` names the reads of an answer without anything. */
export const untilRead = <R extends Asked>(
  result: R,
  blank: (data: AnswerOf<R>) => boolean,
  unread: (data: AnswerOf<R>) => Reads | null = () => null,
): R => {
  const { data } = result
  if (!data) return result
  if (blank(data)) return { ...result, data: undefined, isLoading: true }
  const reads = unread(data)
  return reads && reads.unavailable > 0
    ? { ...result, data: undefined, isError: true, error: unreadOf(data, reads) }
    : result
}
