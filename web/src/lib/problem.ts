export type Problem = {
  title: string
  detail: string
  code: string
  status: number
  requestId: string
  retryAfterS: number | null
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const text = (v: unknown): string => (typeof v === 'string' ? v : '')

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
  }
}

const synthetic = (title: string, detail: string, code: string, status: number): Problem => ({
  title,
  detail,
  code,
  status,
  requestId: '',
  retryAfterS: null,
})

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
      'The request got no answer. Check that versatile-actions is running and that your network is up.',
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
  if (numeric > 0)
    return synthetic(
      `Request failed (HTTP ${numeric})`,
      'The server refused the request.',
      'internal',
      numeric,
    )
  return synthetic('Something went wrong', 'The request failed for an unknown reason.', 'internal', 0)
}

const recovery: Record<string, string> = {
  not_found: 'The item does not exist or you cannot see it. Check the link.',
  forbidden: 'Your account has no access to this repository.',
  unauthenticated: 'Sign in again, then retry.',
  rate_limited: 'GitHub or this server is throttling requests. Wait a moment, then retry.',
  upstream_unavailable: 'GitHub or the server could not be reached. Retry in a moment.',
  bad_request: 'The request was malformed. Reload the page; if it persists, report the request id.',
  not_linked: 'This repository is not linked yet. Link it in the settings, then retry.',
  conflict: 'The data changed while loading. Retry.',
  internal: 'This is a server fault. Retry, and report the request id if it persists.',
}

export const recoveryHint = (code: string): string => recovery[code] ?? recovery['internal'] ?? ''
