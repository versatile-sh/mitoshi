import { describe, expect, it } from 'vite-plus/test'
import {
  areaPath,
  columnsPath,
  dotsPath,
  linePath,
  mixScene,
  sceneOrigin,
  type Layer,
  type Scene,
} from './scene'

const plot = { w: 116, h: 118 }

const layer = (over: Partial<Layer> = {}): Layer => ({
  key: 'a',
  as: 'bar',
  t: [0, 10, 20],
  x: [18, 38, 58],
  lo: [100, 100, 100],
  hi: [80, 60, 40],
  ...over,
})

const scene = (over: Partial<Scene> = {}): Scene => ({
  axis: { from: 0, to: 50 },
  size: 10,
  plot,
  base: 100,
  w: 10,
  layers: [layer()],
  ...over,
})

describe('sceneOrigin', () => {
  it('grows a new layer from the baseline', () => {
    const from = sceneOrigin(scene({ layers: [] }), scene())
    expect(from?.layers[0]?.hi).toEqual([100, 100, 100])
    expect(from?.layers[0]?.x).toEqual([18, 38, 58])
  })

  it('stays still when the values are the ones on screen', () => {
    expect(sceneOrigin(scene(), scene({ layers: [layer()] }))).toBeNull()
  })

  it('stays still when only the box of the chart changed', () => {
    expect(
      sceneOrigin(scene(), scene({ plot: { w: 200, h: 118 }, layers: [layer({ x: [30, 70, 110] })] })),
    ).toBeNull()
  })

  it('has nothing to move without values', () => {
    expect(sceneOrigin(scene(), scene({ layers: [layer({ t: [], x: [], lo: [], hi: [] })] }))).toBeNull()
  })

  it('starts a value that changed at its old height', () => {
    const next = scene({ layers: [layer({ hi: [50, 60, 40] })] })
    expect(sceneOrigin(scene(), next)?.layers[0]?.hi).toEqual([80, 60, 40])
  })

  describe('when the window moved by one bucket', () => {
    const next = scene({
      axis: { from: 10, to: 60 },
      layers: [layer({ t: [10, 20, 50], x: [18, 38, 98], hi: [60, 40, 30] })],
    })
    const from = sceneOrigin(scene(), next)?.layers[0]

    it('keeps each bucket where its time stood', () => {
      expect(from?.x.slice(0, 2)).toEqual([38, 58])
      expect(from?.hi.slice(0, 2)).toEqual([60, 40])
    })

    it('brings the new bucket in from the right at its own height', () => {
      expect(from?.x[2]).toBe(118)
      expect(from?.hi[2]).toBe(30)
    })
  })

  it('grows a bucket that had no value before', () => {
    const next = scene({
      layers: [
        layer({ t: [0, 10, 20, 30], x: [18, 38, 58, 78], lo: [100, 100, 100, 100], hi: [80, 60, 40, 20] }),
      ],
    })
    expect(sceneOrigin(scene(), next)?.layers[0]?.hi[3]).toBe(100)
  })

  it('keeps the outline when the size of the buckets changed', () => {
    const next = scene({
      axis: { from: -400, to: 100 },
      size: 100,
      layers: [layer({ t: [-400, -300], x: [28, 48], lo: [100, 100], hi: [10, 10] })],
    })
    expect(sceneOrigin(scene(), next)?.layers[0]?.hi).toEqual([70, 50])
  })
})

describe('mixScene', () => {
  it('stands halfway between the two scenes, column width included', () => {
    const to = scene({ w: 20, layers: [layer({ hi: [40, 60, 0] })] })
    const mid = mixScene(scene(), to, 0.5)
    expect(mid.layers[0]?.hi).toEqual([60, 60, 20])
    expect(mid.w).toBe(15)
  })
})

describe('paths of a layer', () => {
  it('draws a column per value, square where the layer does not cap it', () => {
    const path = columnsPath(layer({ cap: [true, false, true] }), 10)
    expect(path.match(/M/g)).toHaveLength(3)
    expect(path.match(/Q/g)).toHaveLength(4)
  })

  it('draws nothing for a column without height', () => {
    expect(columnsPath(layer({ hi: [100, 100, 100] }), 10)).toBe('')
  })

  it('closes an area over its lower edge', () => {
    const path = areaPath(layer({ as: 'edge' }))
    expect(path.startsWith('M18.0,80.0')).toBe(true)
    expect(path.endsWith('Z')).toBe(true)
    expect(path.match(/M/g)).toHaveLength(1)
  })

  it('needs two points for a line and marks a lone one with a dot', () => {
    const one = layer({ t: [0], x: [18], lo: [100], hi: [80] })
    expect(linePath(one)).toBe('')
    expect(areaPath(one)).toBe('')
    expect(dotsPath(one, () => true)).toContain('M14.0,80.0')
  })
})
