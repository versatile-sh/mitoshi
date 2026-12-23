import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createClock } from './now'

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('document', { hidden: false, addEventListener: () => {}, removeEventListener: () => {} })
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('a clock that many follow', () => {
  it('stands as it is when a reader joins, so a list that opens is drawn once', () => {
    const clock = createClock(60_000)
    const first = clock.read()
    const heard = vi.fn()
    clock.subscribe(heard)
    expect(clock.read()).toBe(first)
    vi.advanceTimersByTime(30_000)
    clock.subscribe(() => {})
    expect(clock.read()).toBe(first)
    expect(heard).not.toHaveBeenCalled()
  })

  it('tells everybody the time at every turn', () => {
    const clock = createClock(1000)
    const heard = [vi.fn(), vi.fn()]
    for (const hear of heard) clock.subscribe(hear)
    vi.advanceTimersByTime(2000)
    expect(heard.map((hear) => hear.mock.calls.length)).toEqual([2, 2])
    expect(clock.read()).toBe(Date.now())
  })

  it('rests while nobody follows it', () => {
    const clock = createClock(1000)
    const leave = clock.subscribe(() => {})
    leave()
    expect(vi.getTimerCount()).toBe(0)
    const before = clock.read()
    vi.advanceTimersByTime(5000)
    clock.subscribe(() => {})
    expect(clock.read()).toBe(before)
    vi.advanceTimersByTime(1000)
    expect(clock.read()).toBe(Date.now())
  })
})
