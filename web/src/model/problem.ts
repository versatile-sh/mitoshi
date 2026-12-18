export type ProblemCode =
  | 'not_found'
  | 'forbidden'
  | 'unauthenticated'
  | 'rate_limited'
  | 'upstream_unavailable'
  | 'bad_request'
  | 'not_linked'
  | 'conflict'
  | 'not_ready'
  | 'internal'

export type Problem = {
  type: string
  title: string
  status: number
  detail: string
  code: string
  instance?: string
  request_id?: string
  retry_after_s?: number
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

export const isProblem = (v: unknown): v is Problem =>
  isRecord(v) &&
  typeof v['title'] === 'string' &&
  typeof v['status'] === 'number' &&
  typeof v['code'] === 'string'

const byStatus = (status: number): { code: ProblemCode; title: string } => {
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
    case 0:
      return { code: 'upstream_unavailable', title: 'The service is unreachable' }
    default:
      return { code: 'internal', title: 'Something went wrong' }
  }
}

export const problemFromStatus = (status: number, detail = ''): Problem => {
  const { code, title } = byStatus(status)
  return { type: 'about:blank', title, status, detail, code }
}

export const problemOf = (error: unknown): Problem => {
  if (isProblem(error)) return error
  if (isRecord(error)) {
    if (isProblem(error['data'])) return error['data']
    const status = error['status']
    if (typeof status === 'number') return problemFromStatus(status)
    if (status === 'FETCH_ERROR' || status === 'TIMEOUT_ERROR')
      return problemFromStatus(0, 'The server did not answer. Check that it is running and retry.')
  }
  return problemFromStatus(500)
}
