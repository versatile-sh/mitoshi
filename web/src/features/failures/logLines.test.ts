import { describe, expect, it } from 'vite-plus/test'
import type { Failure } from '../diagnosis/types'
import { causeOf, failureOf, logLinesOf } from './logLines'
import type { Cause } from './report'

const failure = (over: Partial<Failure> = {}): Failure => ({
  id: 'f1',
  job_id: 7,
  kind: 'test',
  title: 'TestRefund failed',
  test: 'TestRefund',
  file: 'internal/refund/refund_test.go',
  line: 131,
  message: 'refund_test.go:131: still open',
  excerpt: ['=== RUN TestRefund', 'refund_test.go:131: still open', '--- FAIL: TestRefund'],
  hint: '',
  ...over,
})

const cause: Cause = causeOf(failure(), 'o/api')

describe('failureOf', () => {
  it('finds the failure of the run a cause was read from', () => {
    const other = failure({ id: 'f0', title: 'TestClose failed', test: 'TestClose' })
    expect(failureOf([other, failure()], cause)?.id).toBe('f1')
    expect(failureOf([other], cause)).toBeUndefined()
  })

  it('knows a failure that names no test', () => {
    const lint = failure({ kind: 'lint', title: 'unused', test: '' })
    expect(failureOf([lint], causeOf(lint, 'o/api'))).toBe(lint)
  })
})

describe('logLinesOf', () => {
  it('shows the lines around the failure and marks the one that failed', () => {
    const { lines, focus } = logLinesOf(cause, failure())
    expect(lines).toHaveLength(3)
    expect(lines[focus]).toBe('refund_test.go:131: still open')
  })

  it('falls back to the line the cause was read from, then to its title', () => {
    expect(logLinesOf(cause, undefined).lines).toEqual(['refund_test.go:131: still open'])
    expect(logLinesOf(cause, failure({ excerpt: null })).lines).toEqual(['refund_test.go:131: still open'])
    expect(logLinesOf({ ...cause, message: '' }, undefined).lines).toEqual(['TestRefund failed'])
  })
})
