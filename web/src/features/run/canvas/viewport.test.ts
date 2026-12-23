import { describe, expect, it } from 'vite-plus/test'
import {
  between,
  detailAt,
  dotPatch,
  fitView,
  heldView,
  isSeen,
  limitsOf,
  revealView,
  textScale,
  zoomAt,
  type View,
} from './viewport'

const stage = { width: 1000, height: 600 }

const seen = (v: View, w: number, h: number) =>
  v.x >= 0 && v.y >= 0 && v.x + w * v.z <= stage.width && v.y + h * v.z <= stage.height

describe('the start of the canvas', () => {
  it('shows everything, however big the picture is', () => {
    for (const [width, height] of [
      [264, 52],
      [1400, 700],
      [9000, 400],
      [300, 12000],
      [40000, 20000],
    ] as const)
      expect(seen(fitView({ width, height }, stage), width, height)).toBe(true)
  })

  it('stands in the middle and never blows a small picture up', () => {
    const v = fitView({ width: 264, height: 52 }, stage)
    expect(v.z).toBeLessThanOrEqual(1.1)
    expect(v.x).toBeCloseTo((1000 - 264 * v.z) / 2)
  })
})

describe('zoom', () => {
  const limits = { least: 0.2, most: 2.5 }

  it('keeps the point under the pointer where it is', () => {
    const v = { x: 40, y: 20, z: 1 }
    const at = { x: 300, y: 200 }
    const next = zoomAt(v, at, 1.5, limits)
    expect((at.x - next.x) / next.z).toBeCloseTo((at.x - v.x) / v.z)
    expect((at.y - next.y) / next.z).toBeCloseTo((at.y - v.y) / v.z)
  })

  it('keeps that point also on the way there', () => {
    const v = { x: 40, y: 20, z: 1 }
    const at = { x: 300, y: 200 }
    const next = zoomAt(v, at, 1.5, limits)
    for (const share of [0, 0.3, 0.8, 1]) {
      const now = between(v, next, share)
      expect((at.x - now.x) / now.z).toBeCloseTo((at.x - v.x) / v.z)
      expect((at.y - now.y) / now.z).toBeCloseTo((at.y - v.y) / v.z)
    }
  })

  it('stops at its limits', () => {
    expect(zoomAt({ x: 0, y: 0, z: 1 }, { x: 0, y: 0 }, 100, limits).z).toBe(2.5)
    expect(zoomAt({ x: 0, y: 0, z: 1 }, { x: 0, y: 0 }, 0.001, limits).z).toBe(0.2)
  })

  it('always lets a reader out as far as the start', () => {
    const huge = { width: 40000, height: 20000 }
    expect(limitsOf(huge, stage).least).toBeCloseTo(fitView(huge, stage).z)
    expect(limitsOf({ width: 300, height: 100 }, stage).least).toBe(0.4)
  })
})

describe('moving around', () => {
  const picture = { width: 1400, height: 700 }

  it('never loses the picture', () => {
    const v = heldView({ x: 5000, y: -5000, z: 1 }, picture, stage)
    expect(v.x).toBeLessThan(stage.width)
    expect(v.y + picture.height).toBeGreaterThan(0)
  })

  it('leaves a view alone that is fine', () => {
    const v = { x: -100, y: -20, z: 1 }
    expect(heldView(v, picture, stage)).toEqual(v)
  })

  it('does not move for a part that is in sight', () => {
    const v = { x: 0, y: 0, z: 1 }
    expect(revealView(v, { x: 100, y: 100, width: 264, height: 52 }, stage)).toBe(v)
  })

  it('moves the least it can for a part that is not', () => {
    const v = { x: 0, y: 0, z: 1 }
    const next = revealView(v, { x: 900, y: 100, width: 264, height: 52 }, stage)
    expect(next).toEqual({ x: 1000 - 24 - 1164, y: 0, z: 1 })
  })

  it('shows the start of a part bigger than the stage', () => {
    const next = revealView({ x: 0, y: 0, z: 1 }, { x: 50, y: 0, width: 4000, height: 50 }, stage)
    expect(next.x).toBe(24 - 50)
  })
})

describe('text far out', () => {
  it('keeps a name of 13 px readable from the size of a phone up', () => {
    for (let z = 0.4; z < 2.5; z += 0.01) expect(13 * textScale(z) * z).toBeGreaterThan(10)
  })

  it('never grows on the way in by more than a small step', () => {
    for (let z = 0.4; z < 0.82; z += 0.01) expect(13 * textScale(z) * z).toBeLessThan(11.5)
  })

  it('takes few steps, so that a zoom writes the nodes again only now and then', () => {
    const steps = new Set(Array.from({ length: 200 }, (_, i) => textScale(0.1 + i / 100)))
    expect(steps.size).toBeLessThan(12)
  })

  it('tells less the further out it goes', () => {
    expect([1, 0.6, 0.3].map(detailAt)).toEqual(['all', 'most', 'names'])
  })
})

describe('the dots', () => {
  const none = { x: 0, y: 0, width: 0, height: 0 }

  it('stay while they cover the view and come again when they do not', () => {
    const v = { x: 0, y: 0, z: 1 }
    const first = dotPatch(v, stage, none, 0)
    expect(first?.gap).toBe(24)
    if (!first) return
    expect(dotPatch({ x: -200, y: 100, z: 1 }, stage, first.rect, first.gap)).toBeNull()
    expect(dotPatch({ x: -5000, y: 0, z: 1 }, stage, first.rect, first.gap)).not.toBeNull()
  })

  it('thin out as the picture gets small', () => {
    expect(dotPatch({ x: 0, y: 0, z: 0.2 }, stage, none, 0)?.gap).toBe(96)
  })
})

describe('what is on the stage', () => {
  const node = { x: 100, y: 100, width: 200, height: 50 }

  it('is a node as long as a corner of it is there', () => {
    expect(isSeen({ x: 0, y: 0, z: 1 }, node, stage)).toBe(true)
    expect(isSeen({ x: -299, y: -149, z: 1 }, node, stage)).toBe(true)
    expect(isSeen({ x: 899, y: 499, z: 1 }, node, stage)).toBe(true)
  })

  it('is none that lies beyond an edge, at any zoom', () => {
    expect(isSeen({ x: -300, y: 0, z: 1 }, node, stage)).toBe(false)
    expect(isSeen({ x: 0, y: -150, z: 1 }, node, stage)).toBe(false)
    expect(isSeen({ x: 0, y: 0, z: 10 }, node, stage)).toBe(false)
    expect(isSeen({ x: 0, y: 580, z: 0.2 }, node, stage)).toBe(false)
  })
})
