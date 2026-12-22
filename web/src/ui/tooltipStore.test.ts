import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import {
  CLOSE_DELAY_MS,
  OPEN_DELAY_MS,
  closeNow,
  isTooltipOpen,
  requestClose,
  requestOpen,
} from './tooltipStore'

describe('tooltipStore', () => {
  beforeEach(() => {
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
    requestOpen('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS - 1)
    expect(isTooltipOpen('a')).toBe(false)
    vi.advanceTimersByTime(1)
    expect(isTooltipOpen('a')).toBe(true)
  })

  it('never opens when the pointer leaves before the delay', () => {
    requestOpen('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS - 100)
    requestClose('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    expect(isTooltipOpen('a')).toBe(false)
  })

  it('never opens over what a press opened before the delay', () => {
    const presses: (() => void)[] = []
    vi.stubGlobal('addEventListener', (type: string, listener: () => void) => {
      if (type === 'pointerdown') presses.push(listener)
    })
    requestOpen('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS - 100)
    presses.forEach((press) => press())
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    expect(isTooltipOpen('a')).toBe(false)
  })

  it('closes after the close delay', () => {
    requestOpen('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    requestClose('a')
    vi.advanceTimersByTime(CLOSE_DELAY_MS - 1)
    expect(isTooltipOpen('a')).toBe(true)
    vi.advanceTimersByTime(1)
    expect(isTooltipOpen('a')).toBe(false)
  })

  it('keeps one tooltip open at a time', () => {
    requestOpen('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    requestOpen('b')
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    expect(isTooltipOpen('a')).toBe(false)
    expect(isTooltipOpen('b')).toBe(true)
  })

  it('stays open when the pointer comes back within the close delay', () => {
    requestOpen('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    requestClose('a')
    vi.advanceTimersByTime(CLOSE_DELAY_MS - 10)
    requestOpen('a')
    vi.advanceTimersByTime(CLOSE_DELAY_MS)
    expect(isTooltipOpen('a')).toBe(true)
  })

  it('closes at once on closeNow', () => {
    requestOpen('a')
    vi.advanceTimersByTime(OPEN_DELAY_MS)
    closeNow()
    expect(isTooltipOpen('a')).toBe(false)
  })
})
