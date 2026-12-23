import { isChunkError } from './chunkError'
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

const NO_ANSWER =
  'No answer came in time, and the server may still be working on it. Look at what is there before you repeat a change.'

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
      return { code: 'upstream_unavailable', title: 'The service is unreachable' }
    case 504:
      return { code: 'timed_out', title: 'This took too long' }
    default:
      return { code: 'internal', title: `Request failed (HTTP ${status})` }
  }
}

/** The problem for an HTTP status that came with no problem body. */
export const fromStatus = (status: number, detail = ''): Problem => {
  const { code, title } = byStatus(status)
  return synthetic(
    title,
    detail || (code === 'timed_out' ? NO_ANSWER : 'The server refused the request.'),
    code,
    status,
  )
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
  if (isChunkError(error))
    return synthetic(
      'This part did not arrive',
      'The connection dropped while it was loading, or Mitoshi was updated since this page was opened.',
      'not_loaded',
      0,
    )
  return synthetic('Something went wrong', 'The request failed for an unknown reason.', 'internal', 0)
}

/** True when the error is an HTTP 404 problem. */
export const isNotFound = (error: unknown): boolean => toProblem(error).status === 404

/** The code of an answer that came and holds nothing, because GitHub did not give the server what it is made from. */
export const UNREAD = 'unread'

const recovery: Record<string, string> = {
  not_found: 'The item does not exist or you cannot see it. Check the link.',
  forbidden: 'This address or this account may not see it. Ask who runs this server to open it.',
  unauthenticated: 'Sign in again, then retry.',
  rate_limited: 'GitHub or this server is throttling requests. Wait a moment, then retry.',
  upstream_unavailable: 'GitHub or the server could not be reached. Retry in a moment.',
  timed_out: '',
  [UNREAD]: '',
  bad_request: 'The request was malformed. Reload the page; if it persists, report the request id.',
  too_many_values: 'Clear the filter and pick fewer.',
  not_linked: 'This needs a GitHub account. Link yours at /auth/link, then retry.',
  conflict: 'The data changed while loading. Retry.',
  not_loaded: 'Reload the page to get it.',
  internal: 'This is a server fault. Retry, and report the request id if it persists.',
}

/** Whether `p` is an answer that was not ready in time and that the page asks for again by itself after `retryAfterS`. A change never is: part of it may have happened. */
export const isLate = (p: Problem): p is Problem & { retryAfterS: number } =>
  p.code === 'timed_out' && p.retryAfterS !== null && p.retryAfterS > 0

/** What a person can do about `p`; empty where its detail says it. */
export const recoveryHint = (p: Problem): string => {
  if (isLate(p))
    return 'What was read so far is kept, and this page asks again by itself. You can wait here or come back later.'
  if (p.code === UNREAD && p.retryAfterS) return 'This page asks again by itself.'
  const hint = own(recovery, p.code) ?? recovery['internal'] ?? ''
  return p.retryAfterS ? `${hint} Retry in ${p.retryAfterS}s.`.trim() : hint
}

const PLAIN_START = /^[a-z]+(?= )/

/** The words of the server as a sentence: a capital and a full stop, but never a changed name at the start. */
export const asSentence = (s: string): string => {
  const begun = PLAIN_START.test(s) ? s.slice(0, 1).toUpperCase() + s.slice(1) : s
  return /[\p{L}\p{N})]$/u.test(begun) ? `${begun}.` : begun
}

/** What a refused save says beside its button, as one sentence. */
export const wordsOf = ({ detail, title }: Problem): string => asSentence(detail || title)
