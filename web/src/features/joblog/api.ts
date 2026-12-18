import { api, currentTransport } from '../../api/api'
import { redirectToLogin } from '../login/redirect'
import type { LogKey, LogText } from './types'

export const MAX_LOG_CHARS = 2_000_000

/** Keeps the end of an oversized log, cut at a line start, with a first line that says output was omitted. */
export const boundLog = (text: string, max = MAX_LOG_CHARS): string => {
  if (text.length <= max) return text
  const tail = text.slice(text.length - max)
  const cut = tail.indexOf('\n')
  const kept = cut === -1 ? tail : tail.slice(cut + 1)
  return `... earlier output omitted: the log is larger than ${Math.round(max / 1_000_000)} MB ...\n${kept}`
}

export const jobLogApi = api.injectEndpoints({
  endpoints: (b) => ({
    jobLog: b.query<LogText, LogKey>({
      keepUnusedDataFor: 60,
      queryFn: async ({ repo, id, attempt, job }, { signal }) => {
        const transport = currentTransport()
        const url = transport.url({ path: 'run/logs', params: { repo, id, attempt, job } })
        try {
          const res = await fetch(url, { headers: { accept: 'text/plain' }, signal })
          const html = (res.headers.get('content-type') ?? '').includes('html')
          if (res.ok && !html) return { data: { text: boundLog(await res.text()) } }
          if (html)
            return {
              error: {
                status: 404,
                data: {
                  title: 'Not found',
                  code: 'not_found',
                  detail: 'No log is stored for this job in the demo data.',
                },
              },
            }
          redirectToLogin(res.status, transport.mode)
          const body: unknown = await res.json().catch(() => null)
          const requestId = res.headers.get('x-request-id')
          const data =
            typeof body === 'object' && body !== null && requestId && !('request_id' in body)
              ? { ...body, request_id: requestId }
              : body
          return { error: { status: res.status, data } }
        } catch {
          return { error: { status: 'FETCH_ERROR', error: 'network' } }
        }
      },
    }),
  }),
})

export const { useJobLogQuery } = jobLogApi
