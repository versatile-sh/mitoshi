import type { FetchBaseQueryError } from '@reduxjs/toolkit/query'
import { api, currentTransport, poll, type RunKey } from '../../api/api'
import { useConfig } from '../../app/config'
import { useLivePollMs } from '../../app/refresh'
import { again } from '../../lib/again'
import { toProblem } from '../../lib/problem'
import type { JobView, StepView } from '../../model/types'
import { redirectToLogin } from '../login/redirect'
import type { LogKey, LogText } from './types'

export const MAX_LOG_CHARS = 2_000_000

const linesIn = (text: string, to: number): number => {
  let lines = 0
  for (let at = text.indexOf('\n'); at >= 0 && at < to; at = text.indexOf('\n', at + 1)) lines += 1
  return lines
}

/** Keeps the end of an oversized log from the start of a line, and counts the lines it leaves out after the `skipped` ones the server left out. */
export const boundLog = (text: string, skipped = 0, max = MAX_LOG_CHARS): LogText => {
  if (text.length <= max) return { text, skipped }
  const cut = text.indexOf('\n', text.length - max) + 1 || text.length - max
  return { text: text.slice(cut), skipped: skipped + linesIn(text, cut) }
}

type LogAnswer = { data: LogText } | { error: FetchBaseQueryError }

const LOST: LogAnswer = { error: { status: 'FETCH_ERROR', error: 'network' } }

const NOT_IN_DEMO: LogAnswer = {
  error: {
    status: 404,
    data: {
      title: 'Not found',
      code: 'not_found',
      detail: 'No log is stored for this job in the demo data.',
    },
  },
}

const readLog = async (url: string, signal: AbortSignal): Promise<LogAnswer> => {
  try {
    const res = await fetch(url, { headers: { accept: 'text/plain' }, signal })
    if ((res.headers.get('content-type') ?? '').includes('html')) return NOT_IN_DEMO
    const skipped = Number(res.headers.get('x-log-skipped-lines') ?? 0) || 0
    if (res.ok) return { data: boundLog(await res.text(), skipped) }
    const body: unknown = await res.json().catch(() => null)
    const requestId = res.headers.get('x-request-id')
    const data =
      typeof body === 'object' && body !== null && requestId && !('request_id' in body)
        ? { ...body, request_id: requestId }
        : body
    return { error: { status: res.status, data } }
  } catch {
    return LOST
  }
}

export const jobLogApi = api.injectEndpoints({
  endpoints: (b) => ({
    jobLog: b.query<LogText, LogKey>({
      keepUnusedDataFor: 60,
      queryFn: async ({ repo, id, attempt, job }, { signal }) => {
        const transport = currentTransport()
        const url = transport.url({ path: 'run/logs', params: { repo, id, attempt, job } })
        const answer = await again(
          () => readLog(url, signal),
          (got) => got === LOST && !signal.aborted,
        )
        if ('error' in answer) redirectToLogin(answer.error.status, transport.mode)
        return answer
      },
    }),
  }),
})

const LOG_PROVIDERS: ReadonlySet<string> = new Set(['github', 'local'])

/** True for a provider that hands out the logs of its jobs. */
export const hasLogs = (provider: string): boolean => LOG_PROVIDERS.has(provider)

/** True for a job that never ran, so that no log of it can exist. */
export const neverRan = (job: JobView): boolean =>
  job.conclusion === 'skipped' || (job.status === 'completed' && !job.started_at)

/** True for a job that has no log yet or never gets one: it was skipped, or no runner has started it. */
export const isSilentJob = (job: JobView): boolean => job.conclusion === 'skipped' || !job.started_at

/** True for a step that wrote nothing into the log of its job: it was skipped, or it has not begun. */
export const isSilentStep = ({ status, conclusion }: Pick<StepView, 'status' | 'conclusion'>): boolean =>
  conclusion === 'skipped' || (status !== 'completed' && status !== 'in_progress')

const LATE_POLL_MS = 15_000

/** The log of a job: read again while the job runs, once more when it ends, and until the provider has it. */
export const useJobLog = (run: RunKey, job: JobView) => {
  const { mode } = useConfig()
  const pollMs = useLivePollMs(5000)
  const done = job.status === 'completed'
  const key = { repo: run.repo, id: run.id, attempt: run.attempt, job: job.id, done }
  const last = jobLogApi.endpoints.jobLog.useQueryState(key)
  const late = toProblem(last.error).code === 'not_ready'
  return jobLogApi.useJobLogQuery(key, {
    skip: neverRan(job),
    ...poll(mode === 'demo' ? 0 : done ? (late ? LATE_POLL_MS : 0) : pollMs),
  })
}
