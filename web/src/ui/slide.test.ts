import { describe, expect, it } from 'vite-plus/test'
import { between, overlay } from './slide'

const home = { x: 0, y: 10, w: 80, h: 20 }
const runs = { x: 100, y: 10, w: 40, h: 20 }

describe('overlay', () => {
  it('draws the mark of one item over another', () => {
    expect(overlay(home, runs)).toBe('translate(-100px, 0px) scale(2, 1)')
  })

  it('never divides by an item without a size', () => {
    expect(overlay(home, { x: 0, y: 0, w: 0, h: 0 })).toBe('translate(0px, 10px) scale(1, 1)')
  })
})

describe('between', () => {
  it('finds where an interrupted mark stands', () => {
    expect(between(home, runs, 0.5)).toEqual({ x: 50, y: 10, w: 60, h: 20 })
    expect(between(home, runs, 0)).toEqual(home)
    expect(between(home, runs, 1)).toEqual(runs)
  })
})
