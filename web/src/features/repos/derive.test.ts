import { describe, expect, it } from 'vite-plus/test'
import { rateTone } from './derive'

describe('rateTone', () => {
  it.each([
    [null, 'muted'],
    [100, 'is-ok'],
    [90, 'is-ok'],
    [89.9, 'is-warn'],
    [70, 'is-warn'],
    [69.9, 'is-bad'],
    [0, 'is-bad'],
  ])('maps %s to %s', (rate, want) => {
    expect(rateTone(rate)).toBe(want)
  })
})
