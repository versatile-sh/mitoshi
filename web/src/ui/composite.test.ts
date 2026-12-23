import { describe, expect, it } from 'vite-plus/test'
import { partsOf, sameScale } from './composite'

const size = (width: number, height: number) => ({ width, height })

describe('partsOf', () => {
  it('finds the baseline, the difference and the received picture beside each other', () => {
    expect(partsOf(size(3840, 800), size(1280, 800))).toEqual({
      expected: { x: 0, y: 0, width: 1280, height: 800 },
      diff: { x: 1280, y: 0, width: 1280, height: 800 },
      actual: { x: 2560, y: 0, width: 1280, height: 800 },
    })
  })

  it('finds them below each other', () => {
    expect(partsOf(size(1280, 2400), size(1280, 800))?.actual).toEqual({
      x: 0,
      y: 1600,
      width: 1280,
      height: 800,
    })
  })

  it('takes the direction that the baseline fits when a third is whole in both', () => {
    expect(partsOf(size(1200, 180), size(1200, 60))?.diff).toMatchObject({ x: 0, y: 60 })
    expect(partsOf(size(3600, 60), size(1200, 60))?.diff).toMatchObject({ x: 1200, y: 0 })
  })

  it('takes a part that is larger than the baseline when the received picture grew', () => {
    expect(partsOf(size(3840, 912), size(1280, 800))?.expected).toMatchObject({ width: 1280, height: 912 })
  })

  it('never cuts a picture that holds the difference alone', () => {
    expect(partsOf(size(1280, 720), size(1280, 720))).toBeNull()
    expect(partsOf(size(1920, 1080), size(1920, 1080))).toBeNull()
  })

  it('goes by the shape of a third when no baseline is there', () => {
    expect(partsOf(size(3840, 800), null)?.actual).toMatchObject({ x: 2560, y: 0 })
    expect(partsOf(size(1920, 3240), null)?.actual).toMatchObject({ x: 0, y: 2160 })
    expect(partsOf(size(1170, 843), null)?.actual).toMatchObject({ x: 780, y: 0 })
    expect(partsOf(size(1280, 800), null)).toBeNull()
  })
})

describe('sameScale', () => {
  it('is needed only when the sizes differ', () => {
    expect(sameScale(size(1280, 800), size(1280, 800))).toBeNull()
    expect(sameScale(size(1280, 800), size(1200, 912))).toEqual({ x: 0, y: 0, width: 1280, height: 912 })
  })
})
