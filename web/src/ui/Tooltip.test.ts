import { describe, expect, it } from 'vite-plus/test'
import { isCut } from './Tooltip'

type Box = { scrollWidth: number; clientWidth: number }

const text = (box: Box) => ({ ...box, matches: () => true, querySelector: () => null })

const button = (box: Box, inside: Box) => ({ ...box, matches: () => false, querySelector: () => inside })

describe('isCut', () => {
  it('is true for a text wider than its place', () => {
    expect(isCut(text({ scrollWidth: 300, clientWidth: 120 }))).toBe(true)
    expect(isCut(text({ scrollWidth: 120, clientWidth: 120 }))).toBe(false)
  })

  it('reads the text inside a button, which is never wider than itself', () => {
    const own = { scrollWidth: 140, clientWidth: 140 }
    expect(isCut(button(own, { scrollWidth: 300, clientWidth: 120 }))).toBe(true)
    expect(isCut(button(own, { scrollWidth: 90, clientWidth: 90 }))).toBe(false)
  })
})
