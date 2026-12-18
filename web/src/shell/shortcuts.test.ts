import { describe, expect, it } from 'vite-plus/test'
import { resolveKey } from './shortcuts'

describe('resolveKey', () => {
  it('arms on g', () => {
    expect(resolveKey(false, 'g')).toEqual({ action: null, armed: true })
  })
  it('completes a g sequence', () => {
    expect(resolveKey(true, 'p')).toEqual({ action: 'prs', armed: false })
    expect(resolveKey(true, 'o')).toEqual({ action: 'overview', armed: false })
    expect(resolveKey(true, 'r')).toEqual({ action: 'runs', armed: false })
  })
  it('drops an unknown second key', () => {
    expect(resolveKey(true, 'x')).toEqual({ action: null, armed: false })
  })
  it('maps single keys', () => {
    expect(resolveKey(false, '/').action).toBe('search')
    expect(resolveKey(false, '?').action).toBe('help')
    expect(resolveKey(false, 'p').action).toBeNull()
  })
})
