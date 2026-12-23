import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import {
  CLOSE_DELAY_MS,
  OPEN_DELAY_MS,
  closeNow,
  openTooltip,
  requestClose,
  requestOpen,
  sayTooltip,
  subscribeTooltip,
  type TipKey,
} from './tooltipStore'

const tip = (title: string): TipKey => ({
  current: { title, description: undefined, placement: 'above', align: 'center' },
})

const at = (left: number) => ({
  getBoundingClientRect: () => ({ left, right: left + 20, top: 100, bottom: 120, width: 20, height: 20 }),
})

const HERE = at(10)
const shown = () => openTooltip()?.words.title

const opened = (key: TipKey) => {
  requestOpen(key, HERE)
  vi.advanceTimersByTime(OPEN_DELAY_MS)
}

describe('the one tooltip of the page', () => {
  let a: TipKey
  let b: TipKey

  beforeEach(() => {
    a = tip('a')
    b = tip('b')
    vi.useFakeTimers()
    vi.stubGlobal('addEventListener', vi.fn())
    vi.stubGlobal('removeEventListener', vi.fn())
  })

  afterEach(() => {
    closeNow()
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('opens only after the open delay', () => {
    requestOpen(a, HERE)
    vi.advanceTimersByTime(OPEN_DELAY_MS - 1)
    expect(shown()).toBeUndefined()
    vi.advanceTimersByTime(1)
    expect(shown()).toBe('a')
    expect(openTooltip()?.spot).toEqual({ x: 20, y: 92 })
  })

  it('never opens when the pointer leaves before the delay', () => {
    requestOpen(a, HERE)
    vi.advanceTimersByTime(OPEN_DELAY_MS - 100)
    requestClose(a)
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    expect(shown()).toBeUndefined()
  })

  it('never opens over what a press opened before the delay', () => {
    const presses: (() => void)[] = []
    vi.stubGlobal('addEventListener', (type: string, listener: () => void) => {
      if (type === 'pointerdown') presses.push(listener)
    })
    requestOpen(a, HERE)
    vi.advanceTimersByTime(OPEN_DELAY_MS - 100)
    presses.forEach((press) => press())
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    expect(shown()).toBeUndefined()
  })

  it('closes after the close delay', () => {
    opened(a)
    requestClose(a)
    vi.advanceTimersByTime(CLOSE_DELAY_MS - 1)
    expect(shown()).toBe('a')
    vi.advanceTimersByTime(1)
    expect(shown()).toBeUndefined()
  })

  it('shows one tooltip at a time, each opening with a turn of its own', () => {
    opened(a)
    const first = openTooltip()?.turn
    opened(b)
    expect(shown()).toBe('b')
    expect(openTooltip()?.turn).not.toBe(first)
  })

  it('stays open when the pointer comes back within the close delay', () => {
    opened(a)
    requestClose(a)
    vi.advanceTimersByTime(CLOSE_DELAY_MS - 10)
    requestOpen(a, HERE)
    vi.advanceTimersByTime(CLOSE_DELAY_MS)
    expect(shown()).toBe('a')
  })

  it('goes to the next piece at once when one tooltip speaks for many', () => {
    opened(a)
    requestOpen(a, at(210))
    expect(openTooltip()?.spot.x).toBe(220)
  })

  it('opens where the pointer is when the delay ends, not where it began', () => {
    requestOpen(a, HERE)
    vi.advanceTimersByTime(OPEN_DELAY_MS - 100)
    requestOpen(a, at(210))
    vi.advanceTimersByTime(100)
    expect(openTooltip()?.spot.x).toBe(220)
  })

  it('follows its words while it is open and wakes nobody when they stay the same', () => {
    opened(a)
    const heard = vi.fn()
    const leave = subscribeTooltip(heard)
    sayTooltip(a, { title: 'a', description: undefined, placement: 'above', align: 'center' })
    sayTooltip(b, { title: 'other', description: undefined, placement: 'above', align: 'center' })
    expect(heard).not.toHaveBeenCalled()
    sayTooltip(a, { title: 'copied', description: undefined, placement: 'above', align: 'center' })
    expect(heard).toHaveBeenCalledOnce()
    expect(shown()).toBe('copied')
    leave()
  })

  it('closes when it has nothing more to say, and does not open with nothing to say', () => {
    opened(a)
    sayTooltip(a, null)
    expect(shown()).toBeUndefined()
    opened(a)
    expect(shown()).toBeUndefined()
  })

  it('closes at once on closeNow', () => {
    opened(a)
    closeNow()
    expect(shown()).toBeUndefined()
  })
})
