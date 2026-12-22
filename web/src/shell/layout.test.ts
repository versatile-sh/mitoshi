import { describe, expect, it } from 'vite-plus/test'
import { navModeOf } from './layout'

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
