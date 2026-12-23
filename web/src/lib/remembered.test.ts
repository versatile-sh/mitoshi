import { describe, expect, it, vi } from 'vite-plus/test'
import { remembered } from './remembered'

const longerThan = (words: readonly string[], least: number): string[] =>
  words.filter((w) => w.length > least)

const watched = (most?: number) => {
  const work = vi.fn(longerThan)
  return { work, ask: remembered(work, (least: number) => String(least), most) }
}

describe('a remembered answer', () => {
  const words = ['run', 'queue', 'workflow']

  it('is worked out once and is the same object for everybody', () => {
    const { work, ask } = watched()
    const first = ask(words, 3)
    expect(first).toEqual(['queue', 'workflow'])
    expect(ask(words, 3)).toBe(first)
    expect(work).toHaveBeenCalledTimes(1)
  })

  it('is another one for another question or another object', () => {
    const { ask } = watched()
    expect(ask(words, 3)).not.toBe(ask(words, 5))
    expect(ask(words, 3)).not.toBe(ask([...words], 3))
  })

  it('is forgotten once enough newer questions were asked', () => {
    const { work, ask } = watched(2)
    ask(words, 1)
    ask(words, 2)
    ask(words, 3)
    ask(words, 1)
    expect(work).toHaveBeenCalledTimes(4)
  })
})
