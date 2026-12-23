import { describe, expect, it } from 'vite-plus/test'
import { navModeOf, readsTimeRange } from './layout'

describe('navModeOf', () => {
  it('is a drawer on a phone, folded or not', () => {
    expect(navModeOf('narrow', false)).toBe('drawer')
    expect(navModeOf('narrow', true)).toBe('drawer')
  })

  it('is the full sidebar on a wide screen until the person folds it', () => {
    expect(navModeOf('wide', false)).toBe('expanded')
    expect(navModeOf('wide', true)).toBe('rail')
  })

  it('is a rail on a middle width, whatever was chosen', () => {
    expect(navModeOf('mid', false)).toBe('rail')
    expect(navModeOf('mid', true)).toBe('rail')
  })
})

describe('readsTimeRange', () => {
  it('offers the range where it changes what is shown', () => {
    expect(readsTimeRange({ name: 'e2e' })).toBe(true)
    expect(readsTimeRange({ name: 'e2e', repo: 'a/b', tab: 'tests' })).toBe(true)
  })

  it('offers none over the history of one test, which has its newest results whatever their date', () => {
    expect(readsTimeRange({ name: 'e2e', repo: 'a/b', test: 'ab12' })).toBe(false)
  })
})
