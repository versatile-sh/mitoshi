import { describe, expect, it } from 'vite-plus/test'
import { recoveryHint, toProblem } from './problem'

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
    })
  })
  it('explains a network failure', () => {
    expect(toProblem({ status: 'FETCH_ERROR', error: 'x' }).code).toBe('upstream_unavailable')
  })
  it('falls back on a bare status', () => {
    expect(toProblem({ status: 502, data: 'bad gateway' }).title).toBe('Request failed (HTTP 502)')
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
