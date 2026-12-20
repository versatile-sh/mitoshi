import { describe, expect, it } from 'vite-plus/test'
import { activeSection, atScrollEnd, spyMargin } from './sectionSpy'

const order = ['a', 'b', 'c']

describe('activeSection', () => {
  it('picks the last section that crosses the line under the bar', () => {
    expect(activeSection(order, new Set(['a', 'b']), 'a', false)).toBe('b')
  })

  it('keeps the section already shown while the line sits in a gap', () => {
    expect(activeSection(order, new Set(), 'b', false)).toBe('b')
  })

  it('falls back to the first section when nothing was shown yet', () => {
    expect(activeSection(order, new Set(), undefined, false)).toBe('a')
  })

  it('ignores a previous section that no longer exists', () => {
    expect(activeSection(order, new Set(), 'gone', false)).toBe('a')
  })

  it('picks the last section once the scroll reached the end', () => {
    expect(activeSection(order, new Set(['a']), 'a', true)).toBe('c')
  })

  it('has no section when there is none', () => {
    expect(activeSection([], new Set(), undefined, false)).toBeUndefined()
  })
})

describe('spyMargin', () => {
  it('shrinks the root to one pixel under the bar', () => {
    expect(spyMargin(48, 400)).toBe('-48px 0px -351px 0px')
  })

  it('never produces a positive margin', () => {
    expect(spyMargin(500, 400)).toBe('-500px 0px -0px 0px')
    expect(spyMargin(-5, 400)).toBe('-0px 0px -404px 0px')
  })
})

describe('atScrollEnd', () => {
  it('is true within the slack of the bottom', () => {
    expect(atScrollEnd({ scrollTop: 599, clientHeight: 400, scrollHeight: 1000 })).toBe(true)
  })

  it('is false in the middle', () => {
    expect(atScrollEnd({ scrollTop: 200, clientHeight: 400, scrollHeight: 1000 })).toBe(false)
  })

  it('is false when nothing scrolls', () => {
    expect(atScrollEnd({ scrollTop: 0, clientHeight: 400, scrollHeight: 400 })).toBe(false)
  })
})
