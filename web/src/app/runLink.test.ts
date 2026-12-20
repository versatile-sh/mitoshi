import { describe, expect, it } from 'vite-plus/test'
import { runLink } from './runLink'

const base = { repo: 'o/r', id: 5, attempt: 1 }

describe('runLink', () => {
  it('opens a finished failed run on its failures', () => {
    expect(runLink({ ...base, status: 'completed', conclusion: 'failure' })).toBe(
      '#/run/o/r/5/1?tab=failures',
    )
    expect(runLink({ ...base, status: 'completed', conclusion: 'timed_out' })).toBe(
      '#/run/o/r/5/1?tab=failures',
    )
  })

  it('opens every other run on its summary', () => {
    expect(runLink({ ...base, status: 'completed', conclusion: 'success' })).toBe('#/run/o/r/5/1')
    expect(runLink({ ...base, status: 'in_progress', conclusion: '' })).toBe('#/run/o/r/5/1')
    expect(runLink(base)).toBe('#/run/o/r/5/1')
  })
})
