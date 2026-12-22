import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { gather } from './gather'

beforeEach(() => void vi.useFakeTimers())
afterEach(() => void vi.useRealTimers())

const collect = () => {
  const taken: number[][] = []
  return { taken, items: gather<number>(1000, (all) => void taken.push(all)) }
}

describe('gather', () => {
  it('hands the first item over at once', () => {
    const { taken, items } = collect()
    items.add(1)
    expect(taken).toEqual([[1]])
  })

  it('hands what comes meanwhile over together, in its order', () => {
    const { taken, items } = collect()
    for (const n of [1, 2, 3, 4]) items.add(n)
    vi.advanceTimersByTime(999)
    expect(taken).toEqual([[1]])
    vi.advanceTimersByTime(1)
    expect(taken).toEqual([[1], [2, 3, 4]])
  })

  it('never hands over more than once in its time, however many come', () => {
    const { taken, items } = collect()
    for (let ms = 0; ms < 10_000; ms += 10) {
      items.add(ms)
      vi.advanceTimersByTime(10)
    }
    expect(taken.length).toBeLessThanOrEqual(11)
    expect(taken.flat()).toHaveLength(1000)
  })

  it('is quick again after a pause', () => {
    const { taken, items } = collect()
    items.add(1)
    vi.advanceTimersByTime(5000)
    items.add(2)
    expect(taken).toEqual([[1], [2]])
  })

  describe('when it stops', () => {
    it('hands over what is left, and nothing later', () => {
      const { taken, items } = collect()
      items.add(1)
      items.add(2)
      items.stop()
      vi.advanceTimersByTime(5000)
      expect(taken).toEqual([[1], [2]])
    })

    it('has nothing to say when nothing is left', () => {
      const { taken, items } = collect()
      items.stop()
      expect(taken).toEqual([])
    })
  })
})
