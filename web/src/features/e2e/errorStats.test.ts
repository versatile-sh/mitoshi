import { describe, expect, it } from 'vite-plus/test'
import demoErrors from '../../../public/demo/e2e/errors.json'
import demoTests from '../../../public/demo/e2e/errors/ef9adea13749f740.json'
import { readErrors, readErrorTests } from './errorStats'

describe('readErrors', () => {
  it('reads the sample whole', () => {
    const got = readErrors(demoErrors)
    expect(got.errors).toHaveLength(got.total)
    expect(got.errors.reduce((n, e) => n + e.count, 0)).toBe(got.failures)
    expect(got.can_read_text).toBe(true)
    expect(got.errors[0]).toMatchObject({
      repo: 'versatile-sh/vtc',
      frameworks: ['playwright'],
      count: 26,
      tests: 2,
      runs: 10,
    })
    expect(got.errors[0]?.last_run.run_number).toBeGreaterThan(0)
  })

  it('keeps the time of an error no report timed unknown, never zero', () => {
    const got = readErrors({ errors: [{ id: 'a' }, { id: 'b', duration_ms: 0 }] })
    expect(got.errors.map((e) => e.duration_ms)).toEqual([null, 0])
  })

  it('has no text unless the server says the reader may see it', () => {
    const got = readErrors({ errors: [{ id: 'a', count: 3 }] })
    expect(got.can_read_text).toBe(false)
    expect(got.errors[0]).toMatchObject({ message: '', count: 3 })
  })
})

describe('readErrorTests', () => {
  it('reads the sample whole', () => {
    const got = readErrorTests(demoTests)
    expect(got.error?.id).toBe('ef9adea13749f740')
    expect(got.tests).toHaveLength(got.error?.tests ?? 0)
    expect(got.tests[0]?.title_path.length).toBeGreaterThan(0)
  })

  it('has no error when no run of the time range had it', () => {
    expect(readErrorTests({ error: null, tests: [], total: 0 })).toMatchObject({ error: null, tests: [] })
  })
})
