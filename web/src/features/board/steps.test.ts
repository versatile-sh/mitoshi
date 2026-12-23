import { describe, expect, it } from 'vite-plus/test'
import { beside, isWithin, MAX_PANES, panesOf, rectsOf, type Node, type Pane } from '../../lib/board'
import { laidOut } from '../../lib/boardLayout'
import { isFigure } from './known'
import { added, notched, reordered, resized, steppedTo } from './steps'

const pane = (id: string, size: number): Pane => ({ id, panel: 'attention', size })
const figure = (id: string, size: number): Pane => ({ id, panel: 'cost', size })

const board: Node = {
  dir: 'row',
  size: 1,
  parts: [pane('a', 0.5), { dir: 'column', size: 0.5, parts: [pane('b', 0.5), pane('c', 0.5)] }],
}

const ids = (n: Node): string[] => panesOf(n).map((p) => p.id)

const seen = (n: Node) =>
  laidOut(n, { w: 1200, h: 600 }, { narrowest: () => 100, lowest: () => 60, isFigure, gap: 1, bar: 40 })

const widthOf = (n: Node, id: string): number => seen(n).boxes.get(id)?.w ?? 0
const heightOf = (n: Node, id: string): number => seen(n).boxes.get(id)?.h ?? 0

describe('a step with an arrow', () => {
  it('goes past the pane on that side', () => {
    expect(ids(steppedTo(board, 'c', 'top'))).toEqual(['a', 'c', 'b'])
    expect(ids(steppedTo(board, 'b', 'left'))).toEqual(['b', 'a', 'c'])
  })

  it('goes along the edge of the board when nothing is on that side', () => {
    const next = steppedTo(board, 'a', 'top')
    expect(rectsOf(next).get('a')).toMatchObject({ x: 0, y: 0, w: 1 })
  })

  it('changes nothing for a pane that is along that edge already', () => {
    expect(steppedTo(board, 'a', 'left')).toBe(board)
  })
})

describe('a notch with Shift and an arrow', () => {
  it('makes the pane wider or narrower, whichever side its line is on', () => {
    expect(widthOf(notched(board, 'a', 'row', true, seen(board)), 'a')).toBe(650)
    expect(widthOf(notched(board, 'b', 'row', true, seen(board)), 'b')).toBeGreaterThan(640)
    expect(widthOf(notched(board, 'b', 'row', false, seen(board)), 'b')).toBeLessThan(560)
  })

  it('makes the pane taller or lower', () => {
    expect(heightOf(notched(board, 'b', 'column', true, seen(board)), 'b')).toBe(325)
    expect(heightOf(notched(board, 'c', 'column', true, seen(board)), 'c')).toBe(324)
  })

  it('changes nothing for a pane that has the whole height', () => {
    expect(notched(board, 'a', 'column', true, seen(board))).toBe(board)
  })

  it('stops where a pane would become too small', () => {
    let next: Node = board
    for (let i = 0; i < 40; i += 1) next = notched(next, 'a', 'row', false, seen(next))
    expect(widthOf(next, 'a')).toBe(100)
  })
})

describe('a pane that is made bigger or smaller', () => {
  const figures: Node = { dir: 'row', size: 0.3, parts: [figure('x', 0.5), figure('y', 0.5)] }
  const n: Node = { dir: 'column', size: 1, parts: [figures, pane('a', 0.7)] }

  it('grows and shrinks in both directions from what is on the screen', () => {
    const next = resized(board, 'b', 1.5, seen(board))
    expect(widthOf(next, 'b')).toBe(719)
    expect(heightOf(next, 'b')).toBe(360)
  })

  it('leaves room to other lists first, and to the figures when there is no other', () => {
    const lists: Node = { ...n, parts: [figures, pane('a', 0.35), pane('b', 0.35)] }
    const smaller = resized(lists, 'a', 0.5, seen(lists))
    expect(heightOf(smaller, 'x')).toBe(60)
    expect(heightOf(smaller, 'b')).toBeGreaterThan(300)
    expect(heightOf(resized(n, 'a', 0.5, seen(n)), 'a')).toBeLessThan(500)
  })

  it('is higher than it needs from then on when it is a figure', () => {
    const next = resized(n, 'x', 1.5, seen(n))
    expect(widthOf(next, 'x')).toBe(720)
    expect(heightOf(next, 'x')).toBeGreaterThan(80)
    expect(heightOf(resized(n, 'x', 0.5, seen(n)), 'x')).toBe(60)
  })
})

describe('the order of reading', () => {
  it('lets a pane change places with the one before or after it', () => {
    expect(ids(reordered(board, 'b', false))).toEqual(['b', 'a', 'c'])
    expect(ids(reordered(board, 'b', true))).toEqual(['a', 'c', 'b'])
  })

  it('ends at the first and the last pane', () => {
    expect(reordered(board, 'a', false)).toBe(board)
    expect(reordered(board, 'c', true)).toBe(board)
  })
})

describe('one more pane', () => {
  it('is the whole of a board that had none', () => {
    expect(added(null, { panel: 'cost', size: 1 })).toMatchObject({ panel: 'cost', size: 1 })
  })

  it('gets an id of its own when its panel is there already', () => {
    const next = added(added(null, { panel: 'cost', size: 1 }), { panel: 'cost', size: 1 })
    expect(new Set(ids(next)).size).toBe(2)
  })

  it('finds a place until the board is full, also where the panes are split as often as they may be', () => {
    let next: Node = pane('p', 1)
    for (let i = 0; i < 6; i += 1) next = beside(next, 'p', i % 2 ? 'bottom' : 'right', pane(`d${i}`, 1))
    while (panesOf(next).length < MAX_PANES) {
      next = added(next, { panel: 'attention', size: 1 })
      expect(isWithin(next)).toBe(true)
    }
  })
})
