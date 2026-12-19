import { describe, expect, it } from 'vite-plus/test'
import { isNotFound, recoveryHint, toProblem } from './problem'

describe('toProblem', () => {
  it('reads a problem+json body', () => {
    const p = toProblem({
      status: 429,
      data: {
        title: 'Rate limited',
        detail: 'Slow down',
        code: 'rate_limited',
        status: 429,
        request_id: 'req_1',
        retry_after_s: 30,
      },
    })
    expect(p).toEqual({
      title: 'Rate limited',
      detail: 'Slow down',
      code: 'rate_limited',
      status: 429,
      requestId: 'req_1',
      retryAfterS: 30,
      pausedUntil: null,
    })
  })
  it('reads the resume time of a rate limit', () => {
    const p = toProblem({ status: 429, data: { code: 'rate_limited', title: 'Too Many Requests', paused_until: '2026-12-19T22:30:00Z' } })
    expect(p.pausedUntil?.toISOString()).toBe('2026-12-19T22:30:00.000Z')
  })
  it('explains a network failure', () => {
    expect(toProblem({ status: 'FETCH_ERROR', error: 'x' }).code).toBe('upstream_unavailable')
  })
  it('maps a bare 404 to not_found', () => {
    expect(toProblem({ status: 404 }).code).toBe('not_found')
  })
  it('falls back on a bare status', () => {
    expect(toProblem({ status: 502, data: 'bad gateway' }).title).toBe('The service is unreachable')
  })
  it('survives a non-object error', () => {
    expect(toProblem(undefined).code).toBe('internal')
  })
})

describe('recoveryHint', () => {
  it('defaults to the internal hint', () => {
    expect(recoveryHint('nope')).toBe(recoveryHint('internal'))
  })
})

describe('isNotFound', () => {
  it('is true for a 404 problem only', () => {
    expect(isNotFound({ status: 404 })).toBe(true)
    expect(isNotFound({ status: 500 })).toBe(false)
    expect(isNotFound(undefined)).toBe(false)
  })
})
