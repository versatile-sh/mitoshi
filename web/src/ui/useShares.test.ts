import { describe, expect, it } from 'vite-plus/test'
import { spanFrom, spansOf } from './useShares'

describe('spansOf', () => {
  it('lays the parts one after the other over the whole bar', () => {
    const spans = spansOf([
      { key: 'ok', value: 6 },
      { key: 'bad', value: 2 },
    ])
    expect(spans.get('ok')).toEqual({ from: 0, size: 0.75 })
    expect(spans.get('bad')).toEqual({ from: 0.75, size: 0.25 })
  })

  it('gives every part of an empty bar no room', () => {
    expect(spansOf([{ key: 'ok', value: 0 }]).get('ok')).toEqual({ from: 0, size: 0 })
  })
})

describe('spanFrom', () => {
  it('draws a part where it stood and as wide as it was', () => {
    expect(spanFrom({ from: 0.75, size: 0.25 }, { from: 0, size: 0.5 }, 200)).toBe(
      'translateX(150px) scaleX(0.5)',
    )
  })

  it('opens a new part from nothing', () => {
    expect(spanFrom(undefined, { from: 0.5, size: 0.5 }, 200)).toBe('scaleX(0)')
  })
})
