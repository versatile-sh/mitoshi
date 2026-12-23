import { describe, expect, it } from 'vite-plus/test'
import { revealInline } from './reveal'

const box = (left: number, right: number, scrollLeft = 0) => ({
  scrollLeft,
  getBoundingClientRect: () => ({ left, right }),
})

describe('revealInline', () => {
  it('scrolls the strip as far as the item needs, in both directions', () => {
    const right = box(0, 100)
    revealInline(right, box(80, 130))
    expect(right.scrollLeft).toBe(30)
    const left = box(0, 100, 50)
    revealInline(left, box(-20, 30))
    expect(left.scrollLeft).toBe(30)
  })

  it('keeps the item clear of the end where a strip that goes on fades', () => {
    const strip = box(0, 100)
    revealInline(strip, box(50, 90), 20)
    expect(strip.scrollLeft).toBe(10)
  })

  it('brings an item out from under the fade at the end', () => {
    const strip = box(0, 100, 10)
    revealInline(strip, box(40, 95), 20)
    expect(strip.scrollLeft).toBe(25)
  })

  it('never pushes the start of a wide item out at the other side', () => {
    const strip = box(0, 100)
    revealInline(strip, box(10, 160), 20)
    expect(strip.scrollLeft).toBe(10)
  })

  it('leaves a strip alone when the item is already in view', () => {
    const strip = box(0, 100, 12)
    revealInline(strip, box(10, 60))
    expect(strip.scrollLeft).toBe(12)
  })
})
