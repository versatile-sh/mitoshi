import { isRecord } from './record'
import { own } from './own'

export type Problem = {
  title: string
  detail: string
  code: string
  status: number
  requestId: string
  retryAfterS: number | null
  pausedUntil: Date | null
}

const text = (v: unknown): string => (typeof v === 'string' ? v : '')

const dateOf = (v: unknown): Date | null => {
  if (typeof v !== 'string') return null
  const at = new Date(v)
  return Number.isNaN(at.getTime()) ? null : at
}

const fromBody = (body: Record<string, unknown>, status: number): Problem | null => {
  const code = text(body['code'])
  const title = text(body['title'])
  if (!code && !title) return null
  const retry = body['retry_after_s']
  return {
    title: title || 'Request failed',
    detail: text(body['detail']),
    code: code || 'internal',
    status: typeof body['status'] === 'number' ? body['status'] : status,
    requestId: text(body['request_id']),
    retryAfterS: typeof retry === 'number' ? retry : null,
    pausedUntil: dateOf(body['paused_until']),
  }
}

const synthetic = (title: string, detail: string, code: string, status: number): Problem => ({
  title,
  detail,
  code,
  status,
  requestId: '',
  retryAfterS: null,
  pausedUntil: null,
})

const byStatus = (status: number): { code: string; title: string } => {
  switch (status) {
    case 400:
      return { code: 'bad_request', title: 'The request was not valid' }
    case 401:
      return { code: 'unauthenticated', title: 'You are not signed in' }
    case 403:
      return { code: 'forbidden', title: 'You do not have access' }
    case 404:
      return { code: 'not_found', title: 'Not found' }
    case 409:
      return { code: 'conflict', title: 'Not available yet' }
    case 429:
      return { code: 'rate_limited', title: 'Too many requests' }
    case 502:
    case 503:
    case 504:
      return { code: 'upstream_unavailable', title: 'The service is unreachable' }
    default:
      return { code: 'internal', title: `Request failed (HTTP ${status})` }
  }
}

/** The problem for an HTTP status that came with no problem body. */
export const fromStatus = (status: number, detail = ''): Problem => {
  const { code, title } = byStatus(status)
  return synthetic(title, detail || 'The server refused the request.', code, status)
}

export const toProblem = (error: unknown): Problem => {
  const e = isRecord(error) ? error : {}
  const status = e['status']
  const data = e['data']
  const numeric = typeof status === 'number' ? status : 0
  if (isRecord(data)) {
    const parsed = fromBody(data, numeric)
    if (parsed) return parsed
  }
  if (status === 'FETCH_ERROR')
    return synthetic(
      'Cannot reach the server',
      'The request got no answer. Check that mitoshi is running and that your network is up.',
      'upstream_unavailable',
      0,
    )
  if (status === 'PARSING_ERROR')
    return synthetic(
      'Unreadable response',
      'The server answered with something that is not JSON.',
      'internal',
      numeric,
    )
  if (numeric > 0) return fromStatus(numeric)
  return synthetic('Something went wrong', 'The request failed for an unknown reason.', 'internal', 0)
}

/** True when the error is an HTTP 404 problem. */
export const isNotFound = (error: unknown): boolean => toProblem(error).status === 404

const recovery: Record<string, string> = {
  not_found: 'The item does not exist or you cannot see it. Check the link.',
  forbidden: 'This address or this account may not see it. Ask who runs this server to open it.',
  unauthenticated: 'Sign in again, then retry.',
  rate_limited: 'GitHub or this server is throttling requests. Wait a moment, then retry.',
  upstream_unavailable: 'GitHub or the server could not be reached. Retry in a moment.',
  bad_request: 'The request was malformed. Reload the page; if it persists, report the request id.',
  not_linked: 'This needs a GitHub account. Link yours at /auth/link, then retry.',
  conflict: 'The data changed while loading. Retry.',
  internal: 'This is a server fault. Retry, and report the request id if it persists.',
}

export const recoveryHint = (code: string): string => own(recovery, code) ?? recovery['internal'] ?? ''
