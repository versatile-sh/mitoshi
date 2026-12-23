import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { whileSeen } from './whileSeen'

const page = { hidden: false, heard: new Set<() => void>() }

const show = (hidden: boolean): void => {
  page.hidden = hidden
  for (const f of page.heard) f()
}

beforeEach(() => {
  vi.useFakeTimers()
  page.hidden = false
  page.heard.clear()
  vi.stubGlobal('document', {
    get hidden() {
      return page.hidden
    },
    addEventListener: (_: string, f: () => void) => page.heard.add(f),
    removeEventListener: (_: string, f: () => void) => page.heard.delete(f),
  })
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('whileSeen', () => {
  it('reads at once and then on every turn', () => {
    const read = vi.fn()
    whileSeen(read, 1000)
    expect(read).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(3000)
    expect(read).toHaveBeenCalledTimes(4)
  })

  it('reads nothing behind another tab, and at once when the tab comes back', () => {
    const read = vi.fn()
    whileSeen(read, 1000)
    show(true)
    vi.advanceTimersByTime(5000)
    expect(read).toHaveBeenCalledTimes(1)
    show(false)
    expect(read).toHaveBeenCalledTimes(2)
  })

  it('reads no more once it was stopped', () => {
    const read = vi.fn()
    const stop = whileSeen(read, 1000)
    stop()
    vi.advanceTimersByTime(5000)
    expect(read).toHaveBeenCalledTimes(1)
    expect(page.heard.size).toBe(0)
  })
})
