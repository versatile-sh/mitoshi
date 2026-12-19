import { describe, expect, it } from 'vite-plus/test'
import { isPaletteCombo, resolveKey } from './shortcuts'

describe('resolveKey', () => {
  it('arms on g', () => {
    expect(resolveKey(false, 'g')).toEqual({ action: null, armed: true })
  })
  it('completes a g sequence', () => {
    expect(resolveKey(true, 'p')).toEqual({ action: 'prs', armed: false })
    expect(resolveKey(true, 'o')).toEqual({ action: 'overview', armed: false })
    expect(resolveKey(true, 'r')).toEqual({ action: 'runs', armed: false })
    expect(resolveKey(true, 'R')).toEqual({ action: 'repos', armed: false })
    expect(resolveKey(true, 'i')).toEqual({ action: 'insights', armed: false })
    expect(resolveKey(true, 'f')).toEqual({ action: 'failures', armed: false })
    expect(resolveKey(true, 'l')).toEqual({ action: 'logs', armed: false })
    expect(resolveKey(true, 't')).toEqual({ action: 'trends', armed: false })
    expect(resolveKey(true, 'm')).toEqual({ action: 'local', armed: false })
    expect(resolveKey(true, 's')).toEqual({ action: 'settings', armed: false })
  })
  it('drops an unknown second key', () => {
    expect(resolveKey(true, 'x')).toEqual({ action: null, armed: false })
  })
  it('maps single keys', () => {
    expect(resolveKey(false, '/').action).toBe('search')
    expect(resolveKey(false, '?').action).toBe('help')
    expect(resolveKey(false, '[').action).toBe('sidebar')
    expect(resolveKey(false, 'b').action).toBe('browse')
    expect(resolveKey(false, 'p').action).toBeNull()
  })
  it('opens the assistant on a only while it is on', () => {
    expect(resolveKey(false, 'a', true)).toEqual({ action: 'assistant', armed: false })
    expect(resolveKey(false, 'a').action).toBeNull()
    expect(resolveKey(true, 'a', true).action).toBeNull()
  })
})

describe('isPaletteCombo', () => {
  it('accepts control or command with k, in either case', () => {
    expect(isPaletteCombo({ key: 'k', ctrlKey: true, metaKey: false })).toBe(true)
    expect(isPaletteCombo({ key: 'K', ctrlKey: false, metaKey: true })).toBe(true)
  })
  it('rejects a bare k or another letter', () => {
    expect(isPaletteCombo({ key: 'k', ctrlKey: false, metaKey: false })).toBe(false)
    expect(isPaletteCombo({ key: 'j', ctrlKey: true, metaKey: false })).toBe(false)
  })
})
