import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { MOTION } from '../../../lib/motion'
import { createGlide } from './glide'

let frames = new Map<number, (now: number) => void>()

let clock = 0

const frameAt = (now: number) => {
  clock = now
  const due = frames
  frames = new Map()
  for (const run of due.values()) run(now)
}

const reduced = (yes: boolean) => vi.stubGlobal('matchMedia', () => ({ matches: yes }))

beforeEach(() => {
  frames = new Map()
  clock = 0
  let id = 0
  vi.stubGlobal('requestAnimationFrame', (run: (now: number) => void) => {
    frames.set(++id, run)
    return id
  })
  vi.stubGlobal('cancelAnimationFrame', (n: number) => frames.delete(n))
  vi.spyOn(performance, 'now').mockImplementation(() => clock)
  reduced(false)
})

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('a movement of the canvas or the timeline', () => {
  it('goes the whole way, further in each frame, and then rests', () => {
    const shares: number[] = []
    createGlide().run((share) => shares.push(share))
    for (const now of [0, MOTION.morph / 3, MOTION.morph / 2, MOTION.morph + 10]) frameAt(now)
    expect(shares).toEqual(shares.toSorted((a, b) => a - b))
    expect([shares[0], shares.at(-1)]).toEqual([0, 1])
    expect(frames.size).toBe(0)
  })

  it('gives way to the next one', () => {
    const glide = createGlide()
    const [first, second] = [vi.fn(), vi.fn()]
    glide.run(first)
    glide.run(second)
    frameAt(MOTION.morph)
    expect(first).not.toHaveBeenCalled()
    expect(second).toHaveBeenLastCalledWith(1)
  })

  it('stops where it is', () => {
    const glide = createGlide()
    const step = vi.fn()
    glide.run(step)
    frameAt(MOTION.morph / 2)
    glide.stop()
    frameAt(MOTION.morph)
    expect(step).toHaveBeenCalledTimes(1)
  })

  it('is over at once for a reader who wants no movement', () => {
    reduced(true)
    const step = vi.fn()
    createGlide().run(step)
    expect(step.mock.calls).toEqual([[1]])
    expect(frames.size).toBe(0)
  })
})
