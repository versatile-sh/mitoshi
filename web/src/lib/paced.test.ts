import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { paced } from './paced'

const page = { hidden: false, heard: new Set<() => void>() }

const show = async (hidden: boolean): Promise<void> => {
  page.hidden = hidden
  for (const f of page.heard) f()
  await vi.advanceTimersByTimeAsync(0)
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

describe('paced', () => {
  it('reads at once, and again after the time that each answer names', async () => {
    const read = vi.fn<() => Promise<number>>().mockResolvedValueOnce(5000).mockResolvedValue(10_000)
    paced(read, 15_000)
    expect(read).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(5000)
    expect(read).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(9999)
    expect(read).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(1)
    expect(read).toHaveBeenCalledTimes(3)
  })

  it('goes on in its usual pace after an answer without a time and after one that failed', async () => {
    const read = vi
      .fn<() => Promise<number> | void>()
      .mockReturnValueOnce(undefined)
      .mockRejectedValueOnce(new Error('no route'))
      .mockResolvedValue(1000)
    paced(read, 15_000)
    await vi.advanceTimersByTimeAsync(15_000)
    expect(read).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(15_000)
    expect(read).toHaveBeenCalledTimes(3)
  })

  it('never asks again before the answer is here', async () => {
    const waiting: ((ms: number) => void)[] = []
    const read = vi.fn(() => new Promise<number>((done) => void waiting.push(done)))
    paced(read, 1000)
    await vi.advanceTimersByTimeAsync(60_000)
    await show(true)
    await show(false)
    expect(read).toHaveBeenCalledTimes(1)
    waiting[0]?.(1000)
    await vi.advanceTimersByTimeAsync(1000)
    expect(read).toHaveBeenCalledTimes(2)
  })

  it('reads nothing behind another tab, and at once when the tab comes back', async () => {
    const read = vi.fn(() => Promise.resolve(1000))
    paced(read, 1000)
    await show(true)
    await vi.advanceTimersByTimeAsync(60_000)
    expect(read).toHaveBeenCalledTimes(1)
    await show(false)
    expect(read).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(1000)
    expect(read).toHaveBeenCalledTimes(3)
  })

  it('reads no more once it was stopped, also while an answer is on its way', async () => {
    const read = vi.fn(() => Promise.resolve(1000))
    paced(read, 1000)()
    await vi.advanceTimersByTimeAsync(5000)
    expect(read).toHaveBeenCalledTimes(1)
    expect(page.heard.size).toBe(0)
  })
})
