import { describe, expect, it } from 'vite-plus/test'
import { stepsOf, type Spot } from './glide'

type Tree = { [name: string]: string[] }

const tree: Tree = { page: ['top', 'grid'], grid: ['left', 'right'] }

const partsOf = (name: string): string[] => tree[name] ?? []

const at = (spots: Record<string, Spot>): Map<string, Spot> => new Map(Object.entries(spots))

const before = at({
  top: { x: 0, y: 0 },
  grid: { x: 0, y: 40 },
  left: { x: 0, y: 40 },
  right: { x: 300, y: 40 },
})

const steps = (now: Record<string, Spot>, scrolled = 0) =>
  stepsOf(partsOf('page'), partsOf, before, at(now), scrolled)

describe('stepsOf', () => {
  it('moves a part that went down as one, never its children again', () => {
    expect(
      steps({
        top: { x: 0, y: 0 },
        grid: { x: 0, y: 140 },
        left: { x: 0, y: 140 },
        right: { x: 300, y: 140 },
      }),
    ).toEqual([{ el: 'grid', x: 0, y: -100 }])
  })

  it('moves only the child that found another place in a part that stayed', () => {
    expect(
      steps({
        top: { x: 0, y: 0 },
        grid: { x: 0, y: 40 },
        left: { x: 0, y: 40 },
        right: { x: 0, y: 240 },
      }),
    ).toEqual([{ el: 'right', x: 300, y: -200 }])
  })

  it('moves what found another place inside a part that moved by the rest of the way', () => {
    expect(
      steps({
        top: { x: 0, y: 0 },
        grid: { x: 0, y: 140 },
        left: { x: 0, y: 140 },
        right: { x: 320, y: 140 },
      }),
    ).toEqual([
      { el: 'grid', x: 0, y: -100 },
      { el: 'right', x: -20, y: 0 },
    ])
  })

  it('moves nothing when the browser scrolled by what was added above', () => {
    expect(steps({ top: { x: 0, y: 60 }, grid: { x: 0, y: 100 } }, 60)).toEqual([])
  })

  it('leaves out what is new, what is gone and what moved less than a pixel', () => {
    expect(steps({ top: { x: 0.4, y: 0 }, other: { x: 9, y: 9 } })).toEqual([])
  })
})
