import { describe, expect, it } from 'vite-plus/test'
import { reviewLook } from './context'

describe('reviewLook', () => {
  it('reads a reviewer state and keeps an unknown one as its own words', () => {
    expect(reviewLook('APPROVED')).toEqual({ tone: 'ok', label: 'approved' })
    expect(reviewLook('CHANGES_REQUESTED').tone).toBe('danger')
    expect(reviewLook('SOMETHING_NEW')).toEqual({ tone: 'neutral', label: 'something_new' })
    expect(reviewLook('constructor').label).toBe('constructor')
  })
})
