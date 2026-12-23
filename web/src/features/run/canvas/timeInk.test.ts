import { describe, expect, it } from 'vite-plus/test'
import { placeOfWord } from './timeInk'

describe('the place of a word on the timeline', () => {
  it('is written without a transform, which would make a layer of each word', () => {
    const place = placeOfWord({ x: 120, y: 36, width: 80, tone: 'work', text: 'Build the shop' })
    expect(place).toBe('inline-size:80px;inset:27px auto auto 120px')
  })
})
