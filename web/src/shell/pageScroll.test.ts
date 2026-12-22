import { describe, expect, it } from 'vite-plus/test'
import { scrollOf, thumbOf } from './pageScroll'

describe('thumbOf', () => {
  it('shows nothing when all of the content is on screen', () => {
    expect(thumbOf(800, 800, 0, 800)).toBeNull()
    expect(thumbOf(800, 801, 0, 800)).toBeNull()
    expect(thumbOf(0, 0, 0, 0)).toBeNull()
  })

  it('is as long as the share of the content on screen', () => {
    expect(thumbOf(500, 1000, 0, 500)).toEqual({ size: 250, at: 0 })
  })

  it('reaches the end of the rail with the end of the content', () => {
    expect(thumbOf(500, 1000, 500, 500)).toEqual({ size: 250, at: 250 })
  })

  it('stays long enough to catch in a very long page', () => {
    expect(thumbOf(500, 500_000, 0, 500)).toEqual({ size: 32, at: 0 })
  })

  it('stays on the rail while the page bounces past its ends', () => {
    expect(thumbOf(500, 1000, -40, 500)?.at).toBe(0)
    expect(thumbOf(500, 1000, 900, 500)?.at).toBe(250)
  })
})

describe('scrollOf', () => {
  it('moves the whole content over the whole rail', () => {
    expect(scrollOf(250, 500, 1000, 500, 250)).toBe(500)
  })

  it('does not move when the thumb fills the rail', () => {
    expect(scrollOf(10, 500, 500, 500, 500)).toBe(0)
  })
})
