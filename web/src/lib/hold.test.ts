import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { forgetSize, holdSizes, letSizesGo, settleSizes, takeSize } from './hold'

let frames: (() => void)[] = []

const nextFrame = (): void => {
  const due = frames
  frames = []
  for (const f of due) f()
}

beforeEach(() => {
  frames = []
  vi.stubGlobal('requestAnimationFrame', (f: () => void) => frames.push(f))
  vi.stubGlobal('cancelAnimationFrame', () => {
    frames = []
  })
})

afterEach(() => {
  letSizesGo()
  while (frames.length > 0) nextFrame()
  vi.unstubAllGlobals()
})

describe('a new size', () => {
  it('is taken at once while nothing is held', () => {
    const seen: number[] = []
    takeSize({}, () => seen.push(1))
    expect(seen).toEqual([1])
  })

  it('waits while a border is pulled, and only the newest one is taken', () => {
    const seen: number[] = []
    const chart = {}
    holdSizes()
    for (const w of [10, 20, 30]) takeSize(chart, () => seen.push(w))
    expect(seen).toEqual([])
    letSizesGo()
    nextFrame()
    expect(seen).toEqual([30])
  })

  it('is taken by a few readers in each frame', () => {
    const seen: string[] = []
    holdSizes()
    for (const name of ['a', 'b', 'c', 'd', 'e']) takeSize({ name }, () => seen.push(name))
    letSizesGo()
    nextFrame()
    expect(seen).toEqual(['a', 'b'])
    nextFrame()
    nextFrame()
    expect(seen).toEqual(['a', 'b', 'c', 'd', 'e'])
    expect(frames).toEqual([])
  })

  it('can be taken while the pointer rests, and the hold goes on', () => {
    const seen: number[] = []
    const chart = {}
    holdSizes()
    takeSize(chart, () => seen.push(1))
    settleSizes()
    nextFrame()
    takeSize(chart, () => seen.push(2))
    expect(seen).toEqual([1])
  })

  it('is forgotten with its reader', () => {
    const seen: number[] = []
    const chart = {}
    holdSizes()
    takeSize(chart, () => seen.push(1))
    forgetSize(chart)
    letSizesGo()
    nextFrame()
    expect(seen).toEqual([])
  })
})
