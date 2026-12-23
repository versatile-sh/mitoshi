import { describe, expect, it } from 'vite-plus/test'
import { isChunkError } from './chunkError'

describe('isChunkError', () => {
  it.each([
    'Failed to fetch dynamically imported module: https://x/assets/RunPage-1.js',
    'error loading dynamically imported module',
    'Importing a module script failed.',
    'Unable to preload CSS for /assets/RunPage-1.css',
  ])('recognises %s', (message) => {
    expect(isChunkError(new TypeError(message))).toBe(true)
  })

  it('rejects an ordinary error and a non-error', () => {
    expect(isChunkError(new Error('x is undefined'))).toBe(false)
    expect(isChunkError('dynamically imported module')).toBe(false)
  })
})
