import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { isE2EErrorsResult } from './e2eErrorsGuard'
import { E2EErrorsView } from './e2eErrorsView'
import { normalizeResult } from './normalize'
import { kindOfTool, resolveResult } from './registry'

vi.stubGlobal('location', { pathname: '/', search: '' })

const lastRun = {
  run_id: 55,
  run_attempt: 1,
  sha: 'fe5dbbc0',
  untrusted: { workflow: 'e2e', branch: 'main' },
}

const seen = { runs: 3, first_at: '2026-12-18T10:00:00Z', last_at: '2026-12-20T10:00:00Z', last_run: lastRun }

const error = {
  ...seen,
  repo: 'o/r',
  id: '0123456789abcdef',
  frameworks: ['playwright'],
  count: 7,
  tests: 2,
  duration_ms: null,
  untrusted: { message: 'TypeError: <img src=x> is not a function' },
}

const errors = {
  errors: [error],
  total: 9,
  truncated: true,
  failures: 40,
  can_read_text: true,
  coverage: {},
  notice: 'n',
}

const oneError = {
  ...errors,
  total: 1,
  tests: [
    {
      ...seen,
      id: 'a'.repeat(32),
      framework: 'playwright',
      untrusted: { spec: 'tests/pay.spec.ts', project: 'chromium', title: 'Checkout › pays' },
    },
  ],
  tests_total: 4,
}

const html = (payload: unknown): string => {
  const data = normalizeResult('e2e_errors', payload)
  return isE2EErrorsResult(data) ? renderToStaticMarkup(<E2EErrorsView data={data} />) : ''
}

describe('the errors tool', () => {
  it('maps to a kind that takes its payload once its text is lifted', () => {
    expect(kindOfTool('list_e2e_errors')).toBe('e2e_errors')
    for (const payload of [errors, oneError, { ...errors, errors: [] }])
      expect(resolveResult('e2e_errors', normalizeResult('e2e_errors', payload)).status).toBe('ok')
  })

  it('refuses a payload of the wrong shape', () => {
    expect(html({ ...errors, errors: [{ ...error, last_run: {} }] })).toBe('')
    expect(html({ ...oneError, tests: [{ id: 'a' }] })).toBe('')
    expect(html({ ...errors, can_read_text: undefined })).toBe('')
  })
})

describe('E2EErrorsView', () => {
  it('links each error to its page and to its newest run, and says how many were left out', () => {
    const out = html(errors)
    expect(out).toContain('/tests/results/o/r?tab=errors&amp;error=0123456789abcdef')
    expect(out).toContain('/run/o/r/55/1?tab=tests&amp;tool=playwright')
    expect(out).toContain('Showing 1 of 9 errors.')
    expect(out).not.toContain('Tests with this error')
  })

  it('writes the error as text', () => {
    expect(html(errors)).toContain('&lt;img src=x&gt;')
    expect(html(errors)).not.toContain('<img')
  })

  it('lists the tests of one error and opens each in the run where it had it', () => {
    const out = html(oneError)
    expect(out).toContain('Tests with this error')
    expect(out).toContain(`test=${'a'.repeat(32)}`)
    expect(out).toContain('Showing 1 of 4 tests.')
  })

  it('keeps the counts for a reader who may not see the text, and says why it is missing', () => {
    const out = html({ ...errors, can_read_text: false, errors: [{ ...error, untrusted: { message: '' } }] })
    expect(out).toContain('needs the export permission')
    expect(out).toContain('Error 01234567')
    expect(out).toContain('>7<')
  })

  it('says so when nothing failed, and when no run had the error that was asked for', () => {
    expect(html({ ...errors, errors: [], total: 0 })).toContain('No browser test failed')
    expect(html({ ...oneError, errors: [], tests: [], tests_total: 0 })).toContain('had this error')
  })
})
