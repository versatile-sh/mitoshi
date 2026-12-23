import { isPlainRecord, isRecord } from '../../lib/record'
import { freshness } from '../../model/read'
import type { Conclusion, Freshness, Status } from '../../model/types'
import type { RunRoute } from './tabs'

/** One execution of a run, as `GET /api/run/attempts` lists it, newest first. */
export type Attempt = {
  attempt: number
  status: Status
  conclusion: Conclusion
  created_at: string
  started_at: string
  actor: string
}

export type RunAttempts = Freshness & { attempts: Attempt[] }

const STATUSES: readonly Status[] = ['queued', 'waiting', 'in_progress', 'completed', 'pending']
const CONCLUSIONS: readonly Conclusion[] = [
  'success',
  'failure',
  'cancelled',
  'skipped',
  'timed_out',
  'neutral',
]

const str = (v: unknown): string => (typeof v === 'string' ? v : '')

const readAttempt = (v: unknown): Attempt | null => {
  if (!isRecord(v)) return null
  const n = v['attempt']
  if (typeof n !== 'number' || !Number.isSafeInteger(n) || n < 1) return null
  const status = STATUSES.find((s) => s === v['status'])
  if (!status) return null
  return {
    attempt: n,
    status,
    conclusion: CONCLUSIONS.find((c) => c === v['conclusion']) ?? '',
    created_at: str(v['created_at']),
    started_at: str(v['started_at']),
    actor: str(v['actor']),
  }
}

/** Reads the body of `GET /api/run/attempts`: drops malformed rows, sorts newest first and never throws. */
export const readRunAttempts = (body: unknown): RunAttempts => {
  const rows = isRecord(body) && Array.isArray(body['attempts']) ? (body['attempts'] as unknown[]) : []
  const seen = new Set<number>()
  const attempts = rows
    .map(readAttempt)
    .filter((a): a is Attempt => a !== null && !seen.has(a.attempt) && Boolean(seen.add(a.attempt)))
    .toSorted((a, b) => b.attempt - a.attempt)
  return { ...freshness(isPlainRecord(body) ? body : {}), attempts }
}

/** The trigger text: `Latest #N` on the newest attempt, else `Attempt #k of N`. */
export const attemptTrigger = (shown: number, latest: number): string =>
  shown === latest ? `Latest #${latest}` : `Attempt #${shown} of ${latest}`

/** The option title: `Latest attempt #N` for the newest, else `Attempt #k`. */
export const attemptTitle = (attempt: number, latest: number): string =>
  attempt === latest ? `Latest attempt #${attempt}` : `Attempt #${attempt}`

/** The run route of one attempt: the newest is the open-ended attempt 0, the tab stays (the summary only when the link wrote it) and job, step, line and pane are dropped. */
export const attemptRoute = (
  r: RunRoute,
  attempt: number,
  latest: number,
  tab: RunRoute['tab'],
): RunRoute => ({
  name: 'run',
  repo: r.repo,
  id: r.id,
  attempt: attempt === latest ? 0 : attempt,
  ...(tab && (tab !== 'summary' || r.tab === 'summary') ? { tab } : {}),
})

/** Defaults to the nearest earlier attempt, or the next one for the oldest run. */
export const baselineOf = (attempts: Attempt[], shown: number, vs?: number): number | undefined =>
  vs && vs !== shown
    ? vs
    : (attempts.find((a) => a.attempt < shown)?.attempt ??
      attempts.findLast((a) => a.attempt > shown)?.attempt)

/** Pins both attempts and drops selections that belong to a single job. */
export const compareRoute = (r: RunRoute, a: number, b: number): RunRoute => ({
  name: 'run',
  repo: r.repo,
  id: r.id,
  attempt: b,
  tab: 'compare',
  vs: a,
})

/** Routes the single live stream to the newer side, preserving the open-ended latest key. */
export const liveAttempt = (target: number, baseline?: number): number =>
  target === 0 ? 0 : Math.max(target, baseline ?? target)
