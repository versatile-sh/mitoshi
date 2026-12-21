import { describe, expect, it } from 'vite-plus/test'
import { revealBlock, revealInline } from './reveal'

const box = (left: number, right: number, scrollLeft = 0) => ({
  scrollLeft,
  getBoundingClientRect: () => ({ left, right }),
})

const tall = (top: number, bottom: number, scrollTop = 0) => ({
  scrollTop,
  getBoundingClientRect: () => ({ top, bottom }),
})

describe('revealBlock', () => {
  it('brings an item out of view to the middle of the list', () => {
    const list = tall(100, 300, 40)
    revealBlock(list, tall(480, 520))
    expect(list.scrollTop).toBe(340)
  })

  it('leaves the list alone when the item is already in view', () => {
    const list = tall(100, 300, 40)
    revealBlock(list, tall(260, 300))
    expect(list.scrollTop).toBe(40)
  })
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

  it('leaves a strip alone when the item is already in view', () => {
    const strip = box(0, 100, 12)
    revealInline(strip, box(10, 60))
    expect(strip.scrollLeft).toBe(12)
  })
})
