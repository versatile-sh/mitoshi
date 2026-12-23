import { describe, expect, it } from 'vite-plus/test'
import { emsOf, widestOf } from './textWidth'

describe('emsOf', () => {
  it('knows the width of a title within three percent', () => {
    const drawn = 515 / 14
    const said = emsOf('feat: local web app for run records (vtc ui), vtc insight and local scenario si')
    expect(Math.abs(said - drawn) / drawn).toBeLessThan(0.03)
  })

  it('tells narrow letters from wide ones, which a count of letters does not', () => {
    expect(emsOf('illil')).toBeLessThan(emsOf('mmmmm') / 3)
  })

  it('takes a letter it does not know for a wide one, so that no text is cut', () => {
    expect(emsOf('é')).toBeGreaterThanOrEqual(0.58)
    expect(emsOf('中→…')).toBe(3)
  })

  it('is nothing for no text', () => {
    expect(emsOf('')).toBe(0)
  })
})

describe('widestOf', () => {
  it('is what the widest item asks for, rounded up so that a small change moves nothing', () => {
    expect(widestOf([3.1, 7.02, 5], (n) => n)).toBe('7.5rem')
  })

  it('is nothing without items', () => {
    expect(widestOf([], () => 9)).toBe('0rem')
  })
})
