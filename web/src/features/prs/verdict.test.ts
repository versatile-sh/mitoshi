import { describe, expect, it } from 'vite-plus/test'
import { branchCondition, checksCondition, reviewCondition, verdictOf, type Condition } from './verdict'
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

const said = (c: Condition | undefined): string => `${c?.words} | ${c?.note}`

describe('checksCondition', () => {
  describe('with required checks failing', () => {
    it('blocks and counts what is still running', () => {
      const c = checksCondition(rollup({ success: 6, failure: 2, running: 2, required_failing: ['a', 'b'] }))
      expect(c).toMatchObject({ state: 'fail', blocking: true })
      expect(said(c)).toBe('2 required failing | 6 of 10 passed · 2 pending')
    })
  })
  describe('with only optional checks failing', () => {
    it('warns without blocking and says that none of them is required', () => {
      const c = checksCondition(rollup({ success: 9, failure: 1 }))
      expect(c).toMatchObject({ state: 'warn', blocking: false })
      expect(said(c)).toBe('1 failing | None required · 9 of 10 passed')
    })
  })
  describe('with checks running', () => {
    it('waits', () => {
      expect(said(checksCondition(rollup({ success: 7, running: 3 })))).toBe('3 pending | 7 of 10 passed')
      expect(said(checksCondition(rollup({ success: 5, running: 2, skipped: 3 })))).toBe(
        '2 pending | 5 of 7 passed',
      )
    })
  })
  describe('with no checks', () => {
    it('waits for the first report', () => {
      expect(checksCondition(rollup({ total: 0, success: 0 })).state).toBe('wait')
    })
  })
  it('passes when every check passed and says how many were skipped', () => {
    expect(said(checksCondition(rollup()))).toBe('All passed | 10 checks')
    expect(said(checksCondition(rollup({ success: 8, skipped: 2 })))).toBe(
      'All passed | 8 checks · 2 skipped',
    )
  })
})

describe('checksCondition of a commit without CI', () => {
  it('says so instead of counting the checks of other apps as a pass', () => {
    const c = checksCondition(rollup({ total: 1, success: 1 }), true)
    expect(c).toMatchObject({ state: 'warn', blocking: false })
    expect(said(c)).toBe('No CI run | on the latest commit · 1 other check passed')
  })
  it('has no bar, which would be full and green', () => {
    expect(checksCondition(rollup({ total: 1, success: 1 }), true).rollup).toBeUndefined()
    expect(checksCondition(rollup({ total: 1, success: 1 })).rollup).toMatchObject({ success: 1 })
  })
  it('counts the other checks that did not pass', () => {
    expect(said(checksCondition(rollup({ total: 3, success: 2, failure: 1 }), true))).toBe(
      'No CI run | on the latest commit · 2 of 3 other checks passed',
    )
  })
  it('has nothing to add when no app reported', () => {
    expect(said(checksCondition(rollup({ total: 0, success: 0 }), true))).toBe(
      'No CI run | on the latest commit',
    )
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
    expect(c).toMatchObject({ state: 'fail', blocking: true })
    expect(said(c)).toBe('Changes requested | by cy')
  })
  it('blocks while a required approval is missing', () => {
    const c = reviewCondition(context({ review_decision: 'REVIEW_REQUIRED', reviews: [] }))
    expect(c).toMatchObject({ state: 'warn', blocking: true })
    expect(said(c)).toBe('Approval needed | Nobody has approved it yet')
  })
  it('names the approvers', () => {
    expect(said(reviewCondition(context()))).toBe('Approved | by bob')
    const three = ['bob', 'cy', 'di'].map((author) => ({ author, state: 'APPROVED' }))
    expect(reviewCondition(context({ reviews: three })).note).toBe('by bob, cy and 1 more')
    expect(said(reviewCondition(context({ review_decision: 'REVIEW_REQUIRED' })))).toBe(
      'More approvals needed | approved by bob',
    )
  })
  it('tells a pull request that is over in the past, without asking for anything', () => {
    const asked = context({ review_decision: 'REVIEW_REQUIRED', reviews: [] })
    expect(said(reviewCondition(asked, true))).toBe('Not approved | Nobody approved it')
    expect(reviewCondition(asked, true)).toMatchObject({ state: 'none', blocking: false })
    const free = context({ reviews: [] })
    delete free.review_decision
    expect(said(reviewCondition(free, true))).toBe('Not required | Nobody had to approve it')
    expect(said(reviewCondition(free))).toBe('Not required | It can merge without an approval')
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
      expect(said(reviewCondition(context({ available: false })))).toBe(' | GitHub did not send the reviews')
    })
  })
})

describe('branchCondition', () => {
  it('puts a conflict first and names the base', () => {
    expect(said(branchCondition(pr(), context({ mergeable: 'CONFLICTING' }), false))).toBe(
      'Conflicts | with main',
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
      expect(said(branchCondition(pr(), context({ merge_state: 'BLOCKED' }), false))).toBe(
        'Blocked by a rule | of main on GitHub',
      )
      expect(said(branchCondition(pr(), context({ merge_state: 'BLOCKED' }), true))).toBe(
        'No conflicts | with main',
      )
    })
  })
  it('flags a draft, unless its branch conflicts, because no run starts until that is resolved', () => {
    const draft = pr({ draft: true })
    expect(branchCondition(draft, undefined, false).words).toBe('Draft')
    expect(branchCondition(draft, context(), false).words).toBe('Draft')
    expect(branchCondition(draft, context({ mergeable: 'CONFLICTING' }), false).words).toBe('Conflicts')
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
  it('is blocked and says every reason', () => {
    const v = verdictOf(
      pr({ checks: rollup({ success: 8, failure: 2, required_failing: ['lint', 'test'] }) }),
      context({ review_decision: 'REVIEW_REQUIRED', reviews: [], merge_state: 'BEHIND' }),
    )
    expect(v.kind).toBe('blocked')
    expect(v.reason).toBe(
      'Checks: 2 required failing, 8 of 10 passed. Review: approval needed, nobody has approved it yet. Branch: behind main, update the branch to merge.',
    )
  })
  it('waits while checks run', () => {
    expect(verdictOf(pr({ checks: rollup({ success: 8, running: 2 }) }), context()).kind).toBe('waiting')
  })
  it('warns about optional failures', () => {
    expect(verdictOf(pr({ checks: rollup({ success: 9, failure: 1 }) }), context()).kind).toBe('attention')
  })
  it('says nothing about conflicts once the pull request is over, and keeps the place of the branch', () => {
    const unknown = context({ mergeable: 'UNKNOWN', merge_state: 'UNKNOWN' })
    const branch = (state: PrSummary['state']) => said(verdictOf(pr({ state }), unknown).conditions[2])
    expect(branch('merged')).toBe('Merged | into main')
    expect(branch('closed')).toBe('Closed | without merging')
    expect(branch('open')).toBe('Not known yet | GitHub is still looking for conflicts')
  })
  it('reports merged, closed and draft pull requests as such', () => {
    expect(verdictOf(pr({ state: 'merged' }), context()).reason).toBe('Merged into main.')
    expect(verdictOf(pr({ state: 'closed' }), context()).kind).toBe('closed')
    expect(verdictOf(pr({ draft: true }), context()).kind).toBe('draft')
  })
})
