import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { again, PAUSES_MS } from './again'

const isLost = (answer: string): boolean => answer === 'lost'

describe('asking again for what got no answer', () => {
  beforeEach(() => void vi.useFakeTimers())
  afterEach(() => void vi.useRealTimers())

  it('asks once when an answer comes, also a bad one', async () => {
    const ask = vi.fn(async () => 'refused')
    await expect(again(ask, isLost)).resolves.toBe('refused')
    expect(ask).toHaveBeenCalledTimes(1)
  })

  it('takes the answer that comes after a pause', async () => {
    const ask = vi.fn(async () => 'here').mockResolvedValueOnce('lost')
    const answer = again(ask, isLost)
    await vi.advanceTimersByTimeAsync(PAUSES_MS[0] ?? 0)
    await expect(answer).resolves.toBe('here')
    expect(ask).toHaveBeenCalledTimes(2)
  })

  it('gives up after the last pause, within two seconds', async () => {
    const ask = vi.fn(async () => 'lost')
    const answer = again(ask, isLost)
    await vi.advanceTimersByTimeAsync(2000)
    await expect(answer).resolves.toBe('lost')
    expect(ask).toHaveBeenCalledTimes(1 + PAUSES_MS.length)
  })
})
