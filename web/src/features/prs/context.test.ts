import { describe, expect, it } from 'vite-plus/test'
import { decisionLook, mergeLook, reviewLook } from './context'

describe('decisionLook', () => {
  it('names every decision and falls back to no review required', () => {
    expect(decisionLook('APPROVED')).toEqual({ tone: 'ok', label: 'Approved' })
    expect(decisionLook('CHANGES_REQUESTED')).toEqual({ tone: 'danger', label: 'Changes requested' })
    expect(decisionLook('REVIEW_REQUIRED')).toEqual({ tone: 'warn', label: 'Review required' })
    expect(decisionLook(undefined).label).toBe('No review required')
    expect(decisionLook('').label).toBe('No review required')
  })
})

describe('reviewLook', () => {
  it('reads a reviewer state and keeps an unknown one as its own words', () => {
    expect(reviewLook('APPROVED')).toEqual({ tone: 'ok', label: 'approved' })
    expect(reviewLook('CHANGES_REQUESTED').tone).toBe('danger')
    expect(reviewLook('SOMETHING_NEW')).toEqual({ tone: 'neutral', label: 'something_new' })
    expect(reviewLook('constructor').label).toBe('constructor')
  })
})

describe('mergeLook', () => {
  it('puts a conflict before the merge state', () => {
    expect(mergeLook({ mergeable: 'CONFLICTING', merge_state: 'CLEAN' })).toEqual({
      tone: 'danger',
      label: 'Has merge conflicts',
    })
  })
  it('maps the merge states and stays silent on an unknown one', () => {
    expect(mergeLook({ mergeable: 'MERGEABLE', merge_state: 'CLEAN' })?.tone).toBe('ok')
    expect(mergeLook({ mergeable: 'MERGEABLE', merge_state: 'BLOCKED' })?.tone).toBe('danger')
    expect(mergeLook({ mergeable: 'MERGEABLE', merge_state: 'BEHIND' })?.tone).toBe('warn')
    expect(mergeLook({ mergeable: 'UNKNOWN', merge_state: 'UNKNOWN' })).toBeNull()
    expect(mergeLook({})).toBeNull()
    expect(mergeLook({ merge_state: 'toString' })).toBeNull()
  })
})
