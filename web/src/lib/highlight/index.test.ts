import { afterEach, describe, expect, it } from 'vite-plus/test'
import { loadHighlighter, resetHighlighter } from './index'

afterEach(() => resetHighlighter())

describe('loadHighlighter', () => {
  it('fetches the tokenizer chunk once for any number of callers', async () => {
    const [a, b] = [loadHighlighter(), loadHighlighter()]
    expect(a).toBe(b)
    await a
    await expect(loadHighlighter()).resolves.toBeUndefined()
  })
})
