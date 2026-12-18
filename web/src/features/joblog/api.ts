import { api, currentTransport } from '../../api/api'
import { isProblem, problemFromStatus, type Problem } from '../../model/problem'
import type { LogKey, LogText } from './types'

const readProblem = async (res: Response): Promise<Problem> => {
  const requestId = res.headers.get('x-request-id') ?? undefined
  let body: unknown = null
  try {
    body = await res.json()
  } catch {
    body = null
  }
  const base = isProblem(body) ? body : problemFromStatus(res.status)
  return requestId && !base.request_id ? { ...base, request_id: requestId } : base
}

export const jobLogApi = api.injectEndpoints({
  endpoints: (b) => ({
    jobLog: b.query<LogText, LogKey>({
      keepUnusedDataFor: 60,
      queryFn: async ({ repo, id, attempt, job }) => {
        const url = currentTransport().url({ path: 'run/logs', params: { repo, id, attempt, job } })
        try {
          const res = await fetch(url, { headers: { accept: 'text/plain' } })
          const html = (res.headers.get('content-type') ?? '').includes('html')
          if (res.ok && !html) return { data: { text: await res.text() } }
          const problem = html
            ? { ...problemFromStatus(404), detail: 'No log is stored for this job in the demo data.' }
            : await readProblem(res)
          return { error: { status: problem.status, data: problem } }
        } catch {
          return { error: { status: 'FETCH_ERROR', error: 'network' } }
        }
      },
    }),
  }),
})

export const { useJobLogQuery } = jobLogApi
