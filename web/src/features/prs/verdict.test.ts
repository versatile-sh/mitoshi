import { describe, expect, it } from 'vite-plus/test'
import { branchCondition, checksCondition, reviewCondition, verdictOf } from './verdict'
import type { CheckRollup, PrContext, PrSummary } from './types'

const rollup = (over: Partial<CheckRollup> = {}): CheckRollup => ({
  total: 10,
  success: 10,
  failure: 0,
  running: 0,
  queued: 0,
  skipped: 0,
  cancelled: 0,
  state: 'success',
  required_failing: [],
  ...over,
})

const pr = (over: Partial<PrSummary> = {}): PrSummary => ({
  repo: 'o/r',
  number: 7,
  title: 'Speed up shards',
  author: 'amy',
  branch: 'feat/x',
  base: 'main',
  state: 'open',
  draft: false,
  url: 'https://github.com/o/r/pull/7',
  updated_at: '2026-12-18T10:00:00Z',
  head_sha: 'a'.repeat(40),
  checks: rollup(),
  ...over,
})

const context = (over: Partial<PrContext> = {}): PrContext => ({
  available: true,
  review_decision: 'APPROVED',
  mergeable: 'MERGEABLE',
  merge_state: 'CLEAN',
  closing: [],
  reviews: [{ author: 'bob', state: 'APPROVED' }],
  ...over,
})

describe('checksCondition', () => {
  describe('with required checks failing', () => {
    it('blocks and counts what is still running', () => {
      const c = checksCondition(rollup({ success: 6, failure: 2, running: 2, required_failing: ['a', 'b'] }))
      expect(c).toMatchObject({ state: 'fail', blocking: true })
      expect(c.text).toBe('2 required checks failing · 2 pending · 6 of 10 passed')
    })
  })
  describe('with only optional checks failing', () => {
    it('warns without blocking', () => {
      expect(checksCondition(rollup({ success: 9, failure: 1 }))).toMatchObject({
        state: 'warn',
        blocking: false,
      })
    })
  })
  describe('with checks running', () => {
    it('waits', () => {
      expect(checksCondition(rollup({ success: 7, running: 3 })).text).toBe('3 pending · 7 of 10 passed')
    })
  })
  describe('with no checks', () => {
    it('waits for the first report', () => {
      expect(checksCondition(rollup({ total: 0, success: 0 })).state).toBe('wait')
    })
  })
  it('passes when every check passed and says how many were skipped', () => {
    expect(checksCondition(rollup()).text).toBe('All 10 checks passed')
    expect(checksCondition(rollup({ success: 8, skipped: 2 })).text).toBe('All 8 passed · 2 skipped')
  })
})

describe('checksCondition of a commit without CI', () => {
  it('says so instead of counting the checks of other apps as a pass', () => {
    const c = checksCondition(rollup({ total: 1, success: 1 }), true)
    expect(c).toMatchObject({ state: 'warn', blocking: false })
    expect(c.text).toBe('No CI run on this commit · 1 other check passed')
  })
  it('has no bar, which would be full and green', () => {
    expect(checksCondition(rollup({ total: 1, success: 1 }), true).rollup).toBeUndefined()
    expect(checksCondition(rollup({ total: 1, success: 1 })).rollup).toMatchObject({ success: 1 })
  })
  it('counts the other checks that did not pass', () => {
    expect(checksCondition(rollup({ total: 3, success: 2, failure: 1 }), true).text).toBe(
      'No CI run on this commit · 2 of 3 other checks passed',
    )
  })
  it('has nothing to add when no app reported', () => {
    expect(checksCondition(rollup({ total: 0, success: 0 }), true).text).toBe('No CI run on this commit')
  })
  it('still blocks on a required check that failed', () => {
    const c = checksCondition(rollup({ total: 1, success: 0, failure: 1, required_failing: ['a'] }), true)
    expect(c).toMatchObject({ state: 'fail', blocking: true })
  })
  it('does not call the pull request ready to merge', () => {
    expect(verdictOf(pr({ checks: rollup({ total: 1, success: 1 }) }), context(), true).kind).toBe(
      'attention',
    )
  })
})

describe('reviewCondition', () => {
  it('names who asked for changes and blocks', () => {
    const c = reviewCondition(
      context({
        review_decision: 'CHANGES_REQUESTED',
        reviews: [{ author: 'cy', state: 'CHANGES_REQUESTED' }],
      }),
    )
    expect(c).toMatchObject({ state: 'fail', text: 'Changes requested by cy', blocking: true })
  })
  it('blocks while a required approval is missing', () => {
    expect(reviewCondition(context({ review_decision: 'REVIEW_REQUIRED', reviews: [] }))).toMatchObject({
      state: 'warn',
      text: 'An approving review is required',
      blocking: true,
    })
  })
  it('names the approvers', () => {
    expect(reviewCondition(context()).text).toBe('Approved by bob')
  })
  describe('without a review rule', () => {
    it('does not block', () => {
      const c = context({ reviews: [] })
      delete c.review_decision
      expect(reviewCondition(c)).toMatchObject({ state: 'none', blocking: false })
    })
  })
  describe('while the context loads or when the host cannot answer', () => {
    it('waits, then says it is unavailable', () => {
      expect(reviewCondition(undefined).state).toBe('wait')
      expect(reviewCondition(context({ available: false })).text).toBe('Review state unavailable')
    })
  })
})

describe('branchCondition', () => {
  it('puts a conflict first and names the base', () => {
    expect(branchCondition(pr(), context({ mergeable: 'CONFLICTING' }), false).text).toBe(
      'Conflicts with main',
    )
  })
  it('asks to update a branch that is behind', () => {
    expect(branchCondition(pr(), context({ merge_state: 'BEHIND' }), false)).toMatchObject({
      state: 'warn',
      blocking: true,
    })
  })
  describe('when the merge state is blocked', () => {
    it('blames a rule only when checks and review do not explain it', () => {
      expect(branchCondition(pr(), context({ merge_state: 'BLOCKED' }), false).text).toBe(
        'A branch rule blocks the merge',
      )
      expect(branchCondition(pr(), context({ merge_state: 'BLOCKED' }), true).text).toBe(
        'No conflicts with main',
      )
    })
  })
  it('flags a draft before anything else', () => {
    expect(branchCondition(pr({ draft: true }), context(), false).text).toContain('Draft')
  })
  it('waits while GitHub has not worked out the merge state', () => {
    expect(
      branchCondition(pr(), context({ mergeable: 'UNKNOWN', merge_state: 'UNKNOWN' }), false).state,
    ).toBe('wait')
  })
})

describe('verdictOf', () => {
  it('is ready when nothing stands in the way', () => {
    expect(verdictOf(pr(), context())).toMatchObject({ kind: 'ready', tone: 'ok', title: 'Ready to merge' })
  })
  it('is blocked and says every reason in one sentence', () => {
    const v = verdictOf(
      pr({ checks: rollup({ success: 8, failure: 2, required_failing: ['lint', 'test'] }) }),
      context({ review_decision: 'REVIEW_REQUIRED', reviews: [], merge_state: 'BEHIND' }),
    )
    expect(v.kind).toBe('blocked')
    expect(v.summary).toBe(
      '2 required checks failing, an approving review is required and behind main: update the branch.',
    )
  })
  it('waits while checks run', () => {
    expect(verdictOf(pr({ checks: rollup({ success: 8, running: 2 }) }), context()).kind).toBe('waiting')
  })
  it('warns about optional failures', () => {
    expect(verdictOf(pr({ checks: rollup({ success: 9, failure: 1 }) }), context()).kind).toBe('attention')
  })
  it('says nothing about conflicts once the pull request is over', () => {
    const unknown = context({ mergeable: 'UNKNOWN', merge_state: 'UNKNOWN' })
    for (const state of ['merged', 'closed'] as const)
      expect(verdictOf(pr({ state }), unknown).conditions.map((c) => c.key)).toEqual(['checks', 'review'])
    expect(verdictOf(pr(), unknown).conditions.map((c) => c.key)).toEqual(['checks', 'review', 'branch'])
  })
  it('reports merged, closed and draft pull requests as such', () => {
    expect(verdictOf(pr({ state: 'merged' }), context()).summary).toBe('Merged into main.')
    expect(verdictOf(pr({ state: 'closed' }), context()).kind).toBe('closed')
    expect(verdictOf(pr({ draft: true }), context()).kind).toBe('draft')
  })
})
