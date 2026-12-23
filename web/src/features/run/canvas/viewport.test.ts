import { describe, expect, it } from 'vite-plus/test'
import {
  between,
  centred,
  detailAt,
  dotPatch,
  fitView,
  flowIn,
  heldView,
  isAllSeenAt,
  isSeen,
  limitsOf,
  revealView,
  startView,
  stayView,
  TEXT_SCALES,
  textScale,
  zoomAt,
  type Area,
  type Rect,
  type View,
} from './viewport'

const stage = { width: 1000, height: 600 }

const seen = (v: View, w: number, h: number) =>
  v.x >= 0 && v.y >= 0 && v.x + w * v.z <= stage.width && v.y + h * v.z <= stage.height

const edges = (v: View, { y, height }: Rect) => [v.y + y * v.z, v.y + (y + height) * v.z] as const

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

describe('the start of a picture that would be too small to read', () => {
  const content = { width: 4000, height: 3000 }
  const first = { x: 3700, y: 1000, width: 264, height: 74 }

  it('is everything while that can be read', () => {
    expect(startView(content, stage, 0.1, first)).toEqual(fitView(content, stage))
  })

  it('is as much as fits at the least scale, with the part to begin at in the middle', () => {
    const v = startView(content, stage, 0.6, first)
    expect(v.z).toBe(0.6)
    expect(v.y + (first.y + first.height / 2) * v.z).toBeCloseTo(stage.height / 2)
  })

  it('never shows more empty room at an edge than the start of a small picture has', () => {
    const v = startView(content, stage, 0.6, first)
    expect(stage.width - (v.x + content.width * v.z)).toBeCloseTo(28)
    expect(startView(content, stage, 0.6, { ...first, x: 0 }).x).toBe(28)
  })

  it('cuts no name in two at the upper or the lower edge, and keeps the part to begin at in sight', () => {
    for (let y = 0; y < 100; y += 7) {
      const names = Array.from({ length: 30 }, (_, i) => ({
        x: 3700,
        y: y + i * 100,
        width: 264,
        height: 34,
      }))
      const v = startView(content, stage, 0.6, first, names)
      const cut = names.filter((n) => {
        const [from, to] = edges(v, n)
        return (from < 0 && to > 0) || (from < stage.height && to > stage.height)
      })
      expect(cut).toEqual([])
      expect(edges(v, first)[0]).toBeGreaterThan(0)
      expect(edges(v, first)[1]).toBeLessThan(stage.height)
    }
  })

  it('cuts no name at the left edge either: a stage of the run is there whole or not at all', () => {
    for (let x = 1500; x < 1900; x += 23) {
      const at = { x, y: 1000, width: 264, height: 74 }
      const names = Array.from({ length: 11 }, (_, i) => ({
        x: x - 1400 + i * 348,
        y: 900,
        width: 264,
        height: 34,
      }))
      const v = startView(content, stage, 0.6, at, names)
      const [from, to] = [v.x + at.x * v.z, v.x + (at.x + at.width) * v.z]
      const inside = names.map((n) => ({ left: v.x + (n.x + 10) * v.z, right: v.x + (n.x + 254) * v.z }))
      expect(inside.filter((n) => n.left < 0 && n.right > 0)).toEqual([])
      expect(from).toBeGreaterThan(0)
      expect(to).toBeLessThan(stage.width)
    }
  })

  it('cuts the end of one name rather than the beginning of another where one has to be cut', () => {
    const at = { x: 1700, y: 1000, width: 264, height: 74 }
    const long = [
      { x: 700, y: 900, width: 900, height: 34 },
      { x: 1700, y: 900, width: 900, height: 34 },
      { x: 2700, y: 900, width: 900, height: 34 },
    ]
    const v = startView(content, stage, 0.6, at, long)
    const inSight = long.filter((n) => isSeen(v, n, stage))
    expect(inSight.filter((n) => v.x + n.x * v.z < 0)).toEqual([])
    expect(inSight.length).toBeGreaterThan(0)
  })

  it('stays where it is when the part to begin at would leave the stage', () => {
    const tall = { ...first, height: 990 }
    const names = [{ x: 3700, y: 990, width: 264, height: 34 }]
    expect(startView(content, stage, 0.6, tall, names)).toEqual(startView(content, stage, 0.6, tall))
  })

  it('stays in the middle of a side that has the room for all of it', () => {
    const flat = { width: 4000, height: 100 }
    expect(startView(flat, stage, 0.6, { ...first, y: 0 }).y).toBeCloseTo((600 - 60) / 2)
  })
})

describe('a picture that is all in sight at a scale', () => {
  it('may have a third of the usual room around it, and no less', () => {
    expect(isAllSeenAt(1, { width: 981, height: 584 }, stage)).toBe(true)
    expect(isAllSeenAt(1, { width: 982, height: 100 }, stage)).toBe(false)
    expect(isAllSeenAt(1, { width: 100, height: 585 }, stage)).toBe(false)
  })

  it('stands in the middle at that scale', () => {
    const content = { width: 960, height: 300 }
    const v = startView(content, stage, 1, { x: 0, y: 0, width: 264, height: 52 })
    expect(v).toEqual({ x: 20, y: 150, z: 1 })
  })
})

describe('the way a run is read', () => {
  const wide = { width: 1000, height: 700 }
  const small = { width: 700, height: 700 }
  const long = { width: 1656, height: 246 }
  const tree = { width: 1140, height: 540 }
  const column = { width: 556, height: 760 }
  const sizes = { across: long, down: tree, narrow: column }
  const flowAt = (room: Area, least: number) => flowIn(room, least, (flow) => sizes[flow])

  it('is from left to right in a wide room while every name can be read', () => {
    expect(flowAt(wide, 0.5)).toBe('across')
  })

  it('is from top to bottom where only that shows all of it with its names', () => {
    expect(flowAt(wide, 0.6)).toBe('down')
  })

  it('is from left to right again when no way does', () => {
    expect(flowAt(wide, 0.95)).toBe('across')
  })

  it('is from top to bottom in a narrow room, with fewer boxes side by side when the names need that', () => {
    expect(flowAt(small, 0.5)).toBe('down')
    expect(flowAt(small, 0.7)).toBe('narrow')
    expect(flowAt({ width: 390, height: 500 }, 0.9)).toBe('narrow')
  })

  it('is from left to right in a narrow room too low for the other ways, while all of it is in sight', () => {
    expect(flowAt({ width: 800, height: 200 }, 0.4)).toBe('across')
    expect(flowAt({ width: 800, height: 200 }, 0.6)).toBe('narrow')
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

  it('is the same from each of its scales up to the next', () => {
    TEXT_SCALES.forEach((z, i) => {
      expect(textScale(z)).toBe(textScale((TEXT_SCALES[i + 1] ?? 1) * 0.997))
      expect(textScale(z * 0.997)).toBeGreaterThan(i === 0 ? 0 : textScale(z))
    })
    expect(textScale(TEXT_SCALES.at(-1) ?? 0)).toBe(1)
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

describe('a picture that grew', () => {
  it('leaves a part of it where it was on the screen', () => {
    const v = { x: 40, y: -20, z: 0.5 }
    const next = stayView(v, { x: 600, y: 300 }, { x: 640, y: 900 })
    expect(next.z).toBe(v.z)
    expect(next.x + 640 * next.z).toBeCloseTo(v.x + 600 * v.z)
    expect(next.y + 900 * next.z).toBeCloseTo(v.y + 300 * v.z)
  })
})

describe('what the reader looks at', () => {
  const left = { x: 0, y: 0, width: 200, height: 50 }
  const right = { x: 2000, y: 0, width: 200, height: 50 }

  it('is the part nearest to the middle of the stage', () => {
    expect(centred({ x: 400, y: 280, z: 1 }, [right, left], stage)).toBe(left)
    expect(centred({ x: -1600, y: 280, z: 1 }, [left, right], stage)).toBe(right)
  })

  it('is told by the edges of a part, not by its middle', () => {
    const tall = { x: 600, y: 0, width: 200, height: 9000 }
    expect(centred({ x: 0, y: -100, z: 1 }, [left, tall], stage)).toBe(tall)
  })

  it('is nothing in an empty picture', () => {
    expect(centred({ x: 0, y: 0, z: 1 }, [], stage)).toBeUndefined()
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
