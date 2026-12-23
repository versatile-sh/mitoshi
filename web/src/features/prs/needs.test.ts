import { describe, expect, it } from 'vite-plus/test'
import { needOf, standingOf } from './needs'
import { prSummary } from './testData'
import type { CheckRollup, PrSummary } from './types'

const checks = (over: Partial<CheckRollup> = {}): CheckRollup => ({
  total: 4,
  success: 4,
  failure: 0,
  running: 0,
  queued: 0,
  skipped: 0,
  cancelled: 0,
  state: 'success',
  required_failing: [],
  ...over,
})

const asked = (over: Partial<PrSummary> = {}): PrSummary =>
  prSummary({ checks: checks(), review_decision: 'REVIEW_REQUIRED', mergeable: 'MERGEABLE', ...over })

const said = (over: Partial<PrSummary>): string => {
  const { label, why } = standingOf(asked(over))
  return why ? `${label} | ${why}` : label
}

describe('what an open pull request needs next', () => {
  it('is a fix when a check failed, a reviewer asked for changes or the branch conflicts', () => {
    expect(needOf(asked({ checks: checks({ failure: 1 }) }))).toBe('fix')
    expect(needOf(asked({ review_decision: 'CHANGES_REQUESTED' }))).toBe('fix')
    expect(needOf(asked({ mergeable: 'CONFLICTING' }))).toBe('fix')
  })

  it('is the end of the checks before it is a review', () => {
    expect(needOf(asked({ checks: checks({ running: 1 }) }))).toBe('checks')
    expect(needOf(asked({ checks: checks({ queued: 1 }) }))).toBe('checks')
    expect(needOf(asked())).toBe('review')
  })

  it('is only the merge once it is approved, or when nobody has to approve it', () => {
    expect(needOf(asked({ review_decision: 'APPROVED' }))).toBe('merge')
    expect(needOf(asked({ review_decision: 'NONE' }))).toBe('merge')
  })

  it('is nothing for a draft, and unknown when it is over or its reviews were not read', () => {
    expect(needOf(asked({ draft: true, checks: checks({ failure: 1 }) }))).toBe('draft')
    expect(needOf(asked({ state: 'merged' }))).toBeNull()
    expect(needOf(prSummary({ checks: checks() }))).toBeNull()
    expect(needOf(asked({ checks: checks({ total: 0, success: 0, state: 'unknown' }) }))).toBeNull()
  })
})

describe('how a pull request stands', () => {
  it('names every reason for a fix, the required checks by name', () => {
    expect(
      said({
        mergeable: 'CONFLICTING',
        review_decision: 'CHANGES_REQUESTED',
        checks: checks({ failure: 2, required_failing: ['build', 'lint'] }),
      }),
    ).toBe('Needs a fix | Conflicts with main · Changes requested · 2 required checks failed: build, lint')
    expect(said({ checks: checks({ failure: 1 }) })).toBe('Needs a fix | 1 check failed')
  })

  it('says how far the checks are and who is missing', () => {
    expect(said({ checks: checks({ total: 31, success: 8, running: 20, queued: 3 }) })).toBe(
      'Checks running | 8 of 31 checks done',
    )
    expect(said({ checks: checks({ total: 47, success: 25, running: 2, skipped: 20 }) })).toBe(
      'Checks running | 25 of 27 checks done',
    )
    expect(said({})).toBe('Needs review | An approval is missing')
    expect(said({ review_decision: 'APPROVED' })).toBe('Waiting for merge | Approved')
    expect(said({ review_decision: 'NONE' })).toBe('Waiting for merge | No review is required')
  })

  it('does not hide what is broken on a draft', () => {
    expect(said({ draft: true, checks: checks({ failure: 1 }) })).toBe('Draft | 1 check failed')
    expect(said({ draft: true, mergeable: 'CONFLICTING' })).toBe('Draft | Conflicts with main')
    expect(said({ draft: true })).toBe('Draft')
  })

  it('never says more than was read', () => {
    const { review_decision: _none, ...unread } = asked()
    expect(standingOf(unread)).toMatchObject({ label: 'Checks passed', why: 'Its reviews were not read' })
    expect(said({ checks: checks({ total: 0, success: 0, state: 'unknown' }) })).toBe(
      'Not known | Its checks could not be read',
    )
    expect(said({ state: 'merged' })).toBe('Merged')
    expect(said({ state: 'closed' })).toBe('Closed | Without merging')
  })
})
