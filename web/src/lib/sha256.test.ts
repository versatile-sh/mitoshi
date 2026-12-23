import { createHash } from 'node:crypto'
import { describe, expect, it } from 'vite-plus/test'
import { sha256 } from './sha256'

describe('sha256', () => {
  it('gives the digests of the standard', () => {
    expect(sha256('')).toBe('e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855')
    expect(sha256('abc')).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
  })

  it('agrees with another implementation at every length around a block, and in any language', () => {
    const texts = [...Array.from({ length: 130 }, (_, n) => 'a'.repeat(n)), 'web/src/ação/日本.ts']
    for (const text of texts) expect(sha256(text)).toBe(createHash('sha256').update(text).digest('hex'))
  })
})
