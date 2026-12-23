import { describe, expect, it } from 'vite-plus/test'
import { asSentence, fromStatus, isLate, isNotFound, recoveryHint, toProblem, wordsOf } from './problem'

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
    const p = toProblem({
      status: 429,
      data: { code: 'rate_limited', title: 'Too Many Requests', paused_until: '2026-12-19T22:30:00Z' },
    })
    expect(p.pausedUntil?.toISOString()).toBe('2026-12-19T22:30:00.000Z')
  })
  it('explains a network failure', () => {
    expect(toProblem({ status: 'FETCH_ERROR', error: 'x' }).code).toBe('upstream_unavailable')
  })
  it('does not call a piece of the page that never arrived a fault of the server', () => {
    const p = toProblem(new TypeError('Failed to fetch dynamically imported module: https://x/a.js'))
    expect(p).toMatchObject({ code: 'not_loaded', title: 'This part did not arrive' })
    expect(recoveryHint(p)).toBe('Reload the page to get it.')
  })
  it('maps a bare 404 to not_found', () => {
    expect(toProblem({ status: 404 }).code).toBe('not_found')
  })
  it('falls back on a bare status', () => {
    expect(toProblem({ status: 502, data: 'bad gateway' }).title).toBe('The service is unreachable')
    expect(toProblem({ status: 504, data: 'gateway timeout' })).toMatchObject({
      code: 'timed_out',
      title: 'This took too long',
    })
  })
  it('survives a non-object error', () => {
    expect(toProblem(undefined).code).toBe('internal')
  })
})

const hintOf = (code: string, retryAfterS: number | null = null): string =>
  recoveryHint({ ...fromStatus(500), code, retryAfterS })

describe('recoveryHint', () => {
  it('defaults to the internal hint', () => {
    expect(hintOf('nope')).toBe(hintOf('internal'))
    expect(hintOf('forbidden')).not.toBe(hintOf('internal'))
  })
  it('sends the reader of a filter with too many values to the filter', () => {
    expect(hintOf('too_many_values')).toBe('Clear the filter and pick fewer.')
  })
  it('names the wait of a limit', () => {
    expect(hintOf('rate_limited', 30)).toMatch(/Retry in 30s\.$/)
  })
  it('says of an answer that was late that the page asks again by itself', () => {
    expect(hintOf('timed_out', 5)).toContain('this page asks again by itself')
    expect(hintOf('timed_out', 5)).not.toContain('Retry in')
  })
  it('promises to ask again for what was not read only where another try can end otherwise', () => {
    expect(hintOf('unread', 40)).toBe('This page asks again by itself.')
    expect(hintOf('unread')).toBe('')
  })
  it('leaves a change that took too long to its own words', () => {
    expect(hintOf('timed_out')).toBe('')
    expect(toProblem({ status: 504 }).detail).toContain('before you repeat a change')
  })
})

describe('isLate', () => {
  it('is true only where the server says when to ask again', () => {
    const p = fromStatus(504)
    expect(isLate({ ...p, retryAfterS: 5 })).toBe(true)
    expect(isLate(p)).toBe(false)
    expect(isLate({ ...fromStatus(429), retryAfterS: 5 })).toBe(false)
  })
})

describe('asSentence', () => {
  it.each([
    ['the answer was not ready within 28 seconds', 'The answer was not ready within 28 seconds.'],
    ['The run is gone.', 'The run is gone.'],
    ['o/app is not followed', 'o/app is not followed.'],
    ['mitoshi.yaml: line 3 is not YAML', 'mitoshi.yaml: line 3 is not YAML.'],
    ['is it there?', 'Is it there?'],
    ['', ''],
  ])('turns %j into %j', (said, sentence) => {
    expect(asSentence(said)).toBe(sentence)
  })
})

describe('isNotFound', () => {
  it('is true for a 404 problem only', () => {
    expect(isNotFound({ status: 404 })).toBe(true)
    expect(isNotFound({ status: 500 })).toBe(false)
    expect(isNotFound(undefined)).toBe(false)
  })
})

const refused = (data: object): string => wordsOf(toProblem({ status: 400, data }))

describe('wordsOf', () => {
  it('says the reason of the server as a sentence, and the title where it gives none', () => {
    expect(refused({ title: 'Bad request', detail: 'every line names one condition' })).toBe(
      'Every line names one condition.',
    )
    expect(refused({ title: 'Bad request' })).toBe('Bad request.')
  })
})
