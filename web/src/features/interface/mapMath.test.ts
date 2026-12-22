import { describe, expect, it } from 'vite-plus/test'
import {
  canvasOf,
  drawnOn,
  layersOn,
  MOST_BOXES,
  OTHER,
  readingOrder,
  sceneOf,
  stackOf,
  stepOf,
  type Drawn,
} from './mapMath'
import { mapControl, viewMap } from './testData'
import type { Box, MapControl } from './types'

const at = (id: string, box: Box, over: Partial<MapControl> = {}): MapControl =>
  mapControl({ id, places: [{ screen: 0, box, look: true }], ...over })

const drawn = (id: string, box: Box): Drawn => ({ control: at(id, box), box })

const ids = (list: readonly Drawn[]): string => list.map((d) => d.control.id).join(' ')

describe('the order of the boxes', () => {
  it('goes by rows from the top and from the left in a row', () => {
    const list = [
      drawn('foot', [0, 500, 50, 20]),
      drawn('right', [200, 4, 50, 20]),
      drawn('left', [0, 0, 50, 30]),
      drawn('middle', [100, 3, 50, 20]),
    ]
    expect(ids(readingOrder(list))).toBe('left middle right foot')
  })
})

describe('the keys of the map', () => {
  const list = readingOrder([
    drawn('a', [0, 0, 100, 20]),
    drawn('b', [300, 0, 100, 20]),
    drawn('c', [0, 40, 100, 20]),
    drawn('d', [320, 80, 60, 20]),
  ])
  const from = (id: string | undefined, key: string) => stepOf(list, id, key)?.control.id ?? null

  it('reaches every box with the right arrow and stops at the end', () => {
    expect(from('a', 'ArrowRight')).toBe('b')
    expect(from('b', 'ArrowRight')).toBe('c')
    expect(from('d', 'ArrowRight')).toBe('d')
    expect(from('a', 'ArrowLeft')).toBe('a')
  })

  it('goes up and down to the box that lies nearest under or over it', () => {
    expect(from('b', 'ArrowDown')).toBe('d')
    expect(from('a', 'ArrowDown')).toBe('c')
    expect(from('d', 'ArrowUp')).toBe('b')
    expect(from('d', 'ArrowDown')).toBe('d')
  })

  it('goes to both ends, and leaves any other key alone', () => {
    expect(from('c', 'Home')).toBe('a')
    expect(from('c', 'End')).toBe('d')
    expect(from('c', 'Tab')).toBeNull()
    expect(stepOf([], undefined, 'ArrowRight')).toBeNull()
  })
})

describe('what a map shows', () => {
  const controls = [
    at('pay', [10, 300, 80, 20]),
    at('old', [10, 310, 80, 20], { places: [{ screen: 0, box: [10, 310, 80, 20], look: false }] }),
    at('close', [400, 100, 20, 20], {
      in: 'dialog Address',
      places: [{ screen: 0, box: [400, 100, 20, 20], look: false }],
    }),
    at('nav', [0, 0, 60, 20], {
      in: 'navigation',
      shared: true,
      places: [{ screen: 0, box: [0, 0, 60, 20], look: true }],
    }),
    at('foot', [0, 700, 60, 20], {
      in: 'contentinfo',
      shared: true,
      places: [{ screen: 0, box: [0, 700, 60, 20], look: false }],
    }),
    at('flat', [0, 0, 0, 0]),
    at('phone', [0, 0, 50, 20], { places: [{ screen: 1, box: [0, 0, 50, 20], look: true }] }),
  ]
  const view = viewMap({
    controls,
    screens: [
      { screen: 1, viewport: [390, 844], page: [390, 3000] },
      { screen: 0, viewport: [1280, 720], page: [1280, 600] },
    ],
  })

  it('takes the page as one look had it, also for what several views share', () => {
    expect(ids(drawnOn(controls, 0, ''))).toBe('nav pay')
    expect(ids(drawnOn(controls, 0, OTHER))).toBe('old foot')
    expect(ids(drawnOn(controls, 0, 'dialog Address'))).toBe('close')
    expect(layersOn(controls, 0)).toEqual(['', OTHER, 'dialog Address'])
    expect(layersOn(controls, 1)).toEqual([''])
  })

  it('opens the window that shows most of the view', () => {
    const scene = sceneOf(view, {})
    expect(scene?.screen.screen).toBe(0)
    expect(scene?.layer).toBe('')
    expect(scene?.behind).toEqual([])
    expect(scene?.size).toEqual([1280, 720])
  })

  it('follows a control into its layer and to its window, with the page behind', () => {
    const close = sceneOf(view, { control: 'close' })
    expect([close?.layer, close?.home]).toEqual(['dialog Address', 'dialog Address'])
    expect(ids(close?.behind ?? [])).toBe('nav pay')
    expect(sceneOf(view, { control: 'phone', screen: '0' })?.screen.screen).toBe(1)
    expect(sceneOf(view, { control: 'old' })?.layer).toBe(OTHER)
  })

  it('keeps the layer that a person picked, and falls back to the page', () => {
    expect(sceneOf(view, { control: 'close', layer: '' })?.layer).toBe('')
    expect(sceneOf(view, { layer: 'menu Gone' })?.layer).toBe('')
    expect(sceneOf(view, { screen: '1' })?.screen.viewport).toEqual([390, 844])
  })

  it('has nothing to show without a window size', () => {
    expect(sceneOf(viewMap({ screens: [] }), {})).toBeNull()
  })

  it('draws no more boxes than its limit and says how many are left', () => {
    const many = Array.from({ length: MOST_BOXES + 7 }, (_, i) => at(`c${i}`, [0, 30 * i, 20, 20]))
    const scene = sceneOf(viewMap({ controls: many }), {})
    expect(scene?.drawn).toHaveLength(MOST_BOXES)
    expect(scene?.left).toBe(7)
  })
})

describe('the size of the map', () => {
  it('holds the page, the window and every box', () => {
    const screen = { screen: 0, viewport: [1280, 720], page: [1280, 600] } as const
    expect(canvasOf(screen, [])).toEqual([1280, 720])
    expect(canvasOf(screen, [drawn('low', [0, 900, 10, 40])])).toEqual([1280, 940])
    expect(canvasOf({ screen: 0, viewport: [0, 0], page: [0, 0] }, [])).toEqual([1, 1])
  })

  it('puts a small box over the large one around it', () => {
    const stack = stackOf([drawn('small', [5, 5, 10, 10]), drawn('large', [0, 0, 100, 100])])
    expect(stack.get('small')).toBeGreaterThan(stack.get('large') ?? 0)
  })
})
