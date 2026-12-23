import { describe, expect, it } from 'vite-plus/test'
import { folded, type Dir, type Node, type Pane } from './board'
import {
  dropAt,
  evenedAt,
  heldIn,
  laidOut,
  linesAt,
  markOf,
  pulled,
  restOf,
  seamsOf,
  type Box,
  type Laid,
  type Line,
  type Measures,
  type Room,
} from './boardLayout'

const pane = (id: string, size = 1): Pane => ({ id, panel: 'runs', size })
const split = (dir: Dir, parts: Node[], size = 1): Node => ({ dir, size, parts })

const figure = (id: string, size = 1): Pane => ({ id, panel: 'figure', size })

const measures: Measures = {
  narrowest: () => 100,
  lowest: (p, width) => (p.panel === 'figure' && width < 200 ? 80 : 60),
  isFigure: (p) => p.panel === 'figure',
  gap: 1,
  bar: 40,
}
const room: Room = { w: 1201, h: 601 }

const boxOf = (laid: Laid, id: string): Box => {
  const box = laid.boxes.get(id)
  if (!box) throw new Error(`no pane ${id}`)
  return box
}
const lineOf = (laid: Laid, id: string): Line => {
  const line = laid.lines.find((l) => l.id === id)
  if (!line) throw new Error(`no line ${id}: ${laid.lines.map((l) => l.id).join(' ')}`)
  return line
}

const fills = (laid: Laid, { w, h }: Room, gap: number): void => {
  const boxes = [...laid.boxes.values()]
  const covered = boxes.reduce(
    (all, b) => all + (b.w + (b.x + b.w < w ? gap : 0)) * (b.h + (b.y + b.h < h ? gap : 0)),
    0,
  )
  expect(covered).toBe(w * h)
  for (const [i, a] of boxes.entries()) {
    expect([a.x, a.y, a.w, a.h].every(Number.isInteger)).toBe(true)
    for (const b of boxes.slice(i + 1))
      expect(a.x + a.w <= b.x || b.x + b.w <= a.x || a.y + a.h <= b.y || b.y + b.h <= a.y).toBe(true)
  }
}

const board = split('column', [
  split('row', [pane('a', 1 / 3), pane('b', 1 / 3), pane('c', 1 / 3)], 0.2),
  split('row', [pane('d', 0.5), split('column', [pane('e', 0.5), pane('f', 0.5)], 0.5)], 0.8),
])

describe('the layout of a board', () => {
  it('fills the room to the pixel, whatever its size', () => {
    for (const r of [room, { w: 1632, h: 853 }, { w: 1094, h: 532 }, { w: 997, h: 401 }])
      fills(laidOut(board, r, measures), r, 1)
  })

  it('leaves the gap of a roomy density between the panes', () => {
    const laid = laidOut(board, room, { ...measures, gap: 12 })
    expect(boxOf(laid, 'b').x - (boxOf(laid, 'a').x + boxOf(laid, 'a').w)).toBe(12)
    expect(boxOf(laid, 'f').y + boxOf(laid, 'f').h).toBe(room.h)
    expect(boxOf(laid, 'c').x + boxOf(laid, 'c').w).toBe(room.w)
  })

  it('never gives a pane less than its floor while there is room for all', () => {
    const n = split('row', [pane('a', 0.02), pane('b', 0.05), pane('c', 0.93)])
    const laid = laidOut(n, { w: 602, h: 300 }, measures)
    expect(boxOf(laid, 'a').w).toBe(100)
    expect(boxOf(laid, 'b').w).toBe(100)
    expect(boxOf(laid, 'c').w).toBe(400)
  })

  it('makes all smaller alike when the floors do not fit', () => {
    const n = split('column', [pane('a', 0.8), pane('b', 0.1), pane('c', 0.1)])
    const laid = laidOut(n, { w: 300, h: 92 }, measures)
    expect(['a', 'b', 'c'].map((id) => boxOf(laid, id).h)).toEqual([30, 30, 30])
    fills(laid, { w: 300, h: 92 }, 1)
  })

  it('counts the floors of a split in a split', () => {
    const n = split('row', [
      pane('a', 0.95),
      split('column', [pane('b', 0.5), split('row', [pane('c', 0.5), pane('d', 0.5)], 0.5)], 0.05),
    ])
    const laid = laidOut(n, { w: 802, h: 401 }, measures)
    expect(boxOf(laid, 'b').w).toBe(201)
    expect(boxOf(laid, 'a').w).toBe(600)
  })
})

describe('figures alone in a column', () => {
  const figures = (count: number, size = 0.3): Node =>
    split(
      'row',
      Array.from({ length: count }, (_, i) => figure(`f${i}`, 1 / count)),
      size,
    )
  const n = split('column', [figures(3), pane('list', 0.4), pane('chart', 0.3)])
  const laid = laidOut(n, room, measures)

  it('are as high as they need, and the others share the rest by their sizes', () => {
    expect(boxOf(laid, 'f0').h).toBe(60)
    expect(boxOf(laid, 'list').h / boxOf(laid, 'chart').h).toBeCloseTo(4 / 3, 2)
    fills(laid, room, 1)
  })

  it('need more height when they are narrow', () => {
    const narrow = split('column', [figures(8), pane('list', 0.7)])
    expect(boxOf(laidOut(narrow, room, measures), 'f0').h).toBe(80)
    const beside = split('row', [split('column', [figure('a', 0.5), pane('b', 0.5)], 0.15), pane('c', 0.85)])
    expect(boxOf(laidOut(beside, room, measures), 'a')).toMatchObject({ w: 180, h: 80 })
  })

  it('share the room when nothing else is there to take it', () => {
    const only = split('column', [figures(2, 0.5), figure('x', 0.5)])
    expect(boxOf(laidOut(only, room, measures), 'x').h).toBe(300)
    const shut = folded(split('column', [figures(2, 0.5), pane('list', 0.5)]), 'list', true)
    expect(boxOf(laidOut(shut, room, measures), 'f0').h).toBe(560)
  })

  it('keep the height somebody gave them in a window of another size', () => {
    const line = lineOf(laid, '/0')
    const next = pulled(n, line, line.at + 90)
    expect(boxOf(laidOut(next, room, measures), 'f0').h).toBe(150)
    expect(boxOf(laidOut(next, { w: 1201, h: 301 }, measures), 'f0').h).toBe(75)
  })

  it('have what they need again when their line is back, or after a double click on it', () => {
    const line = lineOf(laid, '/0')
    const higher = pulled(n, line, line.at + 90)
    const pulledLine = lineOf(laidOut(higher, room, measures), '/0')
    expect(restOf(pulledLine, [pulledLine], pulledLine.low + 5, 8)).toBe(pulledLine.low)
    for (const back of [pulled(higher, pulledLine, pulledLine.low), evenedAt(higher, pulledLine)])
      expect(boxOf(laidOut(back, { w: 1201, h: 1201 }, measures), 'f0').h).toBe(60)
  })
})

describe('a folded pane in the layout', () => {
  it('is a bar in a column and a strip in a row, and the others take its room', () => {
    const below = laidOut(
      folded(split('column', [pane('a', 0.5), pane('b', 0.5)]), 'a', true),
      room,
      measures,
    )
    expect(boxOf(below, 'a')).toEqual({ x: 0, y: 0, w: 1201, h: 40 })
    expect(boxOf(below, 'b')).toEqual({ x: 0, y: 41, w: 1201, h: 560 })
    const beside = laidOut(folded(split('row', [pane('a', 0.5), pane('b', 0.5)]), 'b', true), room, measures)
    expect(boxOf(beside, 'b')).toEqual({ x: 1161, y: 0, w: 40, h: 601 })
  })

  it('shares a bar with the folded ones beside it', () => {
    let n = board
    for (const id of ['a', 'b', 'c']) n = folded(n, id, true)
    const laid = laidOut(n, room, measures)
    expect(['a', 'b', 'c'].map((id) => boxOf(laid, id).h)).toEqual([40, 40, 40])
    expect(boxOf(laid, 'a').w).toBe(400)
    fills(laid, room, 1)
  })

  it('has no line of its own, but the two open ones around it can still be pulled', () => {
    const n = folded(split('column', [pane('a', 0.4), pane('b', 0.2), pane('c', 0.4)]), 'b', true)
    const laid = laidOut(n, room, measures)
    expect(laid.lines.map((l) => l.between)).toEqual([
      [0, 2],
      [0, 2],
    ])
    const next = laidOut(pulled(n, lineOf(laid, '/1'), lineOf(laid, '/1').at + 100), room, measures)
    expect(boxOf(next, 'a').h - boxOf(laid, 'a').h).toBe(100)
    expect(boxOf(next, 'b')).toEqual({ ...boxOf(laid, 'b'), y: boxOf(laid, 'b').y + 100 })
    expect(
      laidOut(folded(split('row', [pane('a', 0.5), pane('b', 0.5)]), 'a', true), room, measures).lines,
    ).toEqual([])
  })
})

describe('a line that is pulled', () => {
  const laid = laidOut(board, room, measures)

  it('is known before the board has a size', () => {
    for (const n of [board, folded(board, 'b', true), folded(folded(board, 'e', true), 'f', true), pane('a')])
      expect(
        seamsOf(n)
          .map((s) => s.id)
          .toSorted(),
      ).toEqual(
        laidOut(n, room, measures)
          .lines.map((l) => l.id)
          .toSorted(),
      )
  })

  it('stands under the pointer', () => {
    for (const line of laid.lines)
      for (const by of [-90, -13, 17, 88]) {
        const to = Math.min(line.high, Math.max(line.low, line.at + by))
        const next = lineOf(laidOut(pulled(board, line, to), room, measures), line.id)
        expect(Math.abs(next.at - to)).toBeLessThanOrEqual(0.5)
      }
  })

  it('moves the two parts beside it and nothing else', () => {
    const line = lineOf(laid, '0/0')
    const next = laidOut(pulled(board, line, line.at + 50), room, measures)
    expect(boxOf(next, 'a').w).toBe(boxOf(laid, 'a').w + 50)
    expect(boxOf(next, 'b').w).toBe(boxOf(laid, 'b').w - 50)
    for (const id of ['c', 'd', 'e', 'f']) expect(boxOf(next, id)).toEqual(boxOf(laid, id))
  })

  it('stops at the floors of both', () => {
    const line = lineOf(laid, '0/0')
    expect(boxOf(laidOut(pulled(board, line, -500), room, measures), 'a').w).toBe(100)
    expect(boxOf(laidOut(pulled(board, line, 5000), room, measures), 'b').w).toBe(100)
  })

  it('starts where it is seen, even where the floors changed what was asked for', () => {
    const n = split('row', [pane('a', 0.01), pane('b', 0.99)])
    const before = laidOut(n, room, measures)
    const line = lineOf(before, '/0')
    expect(boxOf(laidOut(pulled(n, line, line.at + 1), room, measures), 'a').w).toBe(101)
  })

  it('snaps to a quarter, a third and the half of its split and to a line across from it', () => {
    const line = lineOf(laid, '1/0')
    expect(restOf(line, [line], 604, 8)).toBe(600.5)
    expect(restOf(line, [line], 404, 8)).toBeCloseTo(1201 / 3, 5)
    expect(restOf(line, [line], 296, 8)).toBeCloseTo(1201 / 4, 5)
    expect(restOf(line, [line], 700, 8)).toBe(700)
    const other = lineOf(laid, '0/1')
    expect(restOf(line, laid.lines, other.at + 3, 8)).toBeCloseTo(other.at, 0)
    expect(restOf(line, [line], -50, 8)).toBe(line.low)
  })

  it('makes both sides the same size', () => {
    const line = lineOf(laid, '1/0')
    const next = laidOut(evenedAt(pulled(board, line, 300), line), room, measures)
    expect(Math.abs(boxOf(next, 'd').w - boxOf(next, 'e').w)).toBeLessThanOrEqual(1)
  })
})

describe('lines that meet', () => {
  const laid = laidOut(board, room, measures)
  const upright = lineOf(laid, '1/0')
  const level = lineOf(laid, '1.1/0')
  const idsAt = (x: number, y: number): string[] => linesAt(laid.lines, { x, y }, 4).map((l) => l.id)

  it('are found together where they meet and alone elsewhere', () => {
    expect(idsAt(upright.at, level.at).toSorted()).toEqual([level.id, upright.id].toSorted())
    expect(idsAt(upright.at - 3, level.at + 3).toSorted()).toEqual([level.id, upright.id].toSorted())
    expect(idsAt(upright.at, level.at + 40)).toEqual([upright.id])
    expect(idsAt(upright.at + 40, level.at)).toEqual([level.id])
    expect(idsAt(upright.at + 40, level.at + 40)).toEqual([])
  })

  it('can both be pulled at once', () => {
    const both = pulled(pulled(board, upright, upright.at + 100), level, level.at - 50)
    const next = laidOut(both, room, measures)
    expect(Math.round(lineOf(next, upright.id).at)).toBe(Math.round(upright.at + 100))
    expect(Math.round(lineOf(next, level.id).at)).toBe(Math.round(level.at - 50))
    fills(next, room, 1)
  })
})

describe('the place of a drop', () => {
  const laid = laidOut(board, room, measures)

  it('is the nearest side of the pane below the pointer', () => {
    const { x, y, w, h } = boxOf(laid, 'd')
    expect(dropAt(laid, room, { x: x + 40, y: y + h / 2 }, 24)).toEqual({ side: 'left', on: 'd' })
    expect(dropAt(laid, room, { x: x + w - 30, y: y + h / 2 }, 24)).toEqual({ side: 'right', on: 'd' })
    expect(dropAt(laid, room, { x: x + w / 2, y: y + 30 }, 24)).toEqual({ side: 'top', on: 'd' })
    expect(dropAt(laid, room, { x: x + w / 2, y: y + h - 40 }, 24)).toEqual({ side: 'bottom', on: 'd' })
  })

  it('is a whole edge of the board near its rim, and nothing outside', () => {
    expect(dropAt(laid, room, { x: 5, y: 300 }, 24)).toEqual({ side: 'left', on: null })
    expect(dropAt(laid, room, { x: 600, y: 598 }, 24)).toEqual({ side: 'bottom', on: null })
    expect(dropAt(laidOut(pane('a'), room, measures), room, { x: 5, y: 300 }, 24)).toEqual({
      side: 'left',
      on: 'a',
    })
  })

  it('is found in the gap between two panes as well', () => {
    const { x, w, y } = boxOf(laid, 'a')
    expect(dropAt(laid, room, { x: x + w + 0.5, y: y + 50 }, 24)?.on).toBe('a')
  })

  it('is not lost behind the pane that is carried, which stays inside the board', () => {
    expect(heldIn(400, 260, 1201)).toBe(400)
    expect(heldIn(1100, 260, 1201)).toBe(941)
    expect(heldIn(-30, 260, 1201)).toBe(0)
    expect(heldIn(12, 1400, 1201)).toBe(0)
  })

  it('is marked with half of the pane or a band along the edge', () => {
    const d = boxOf(laid, 'd')
    expect(markOf(laid, room, { side: 'right', on: 'd' })).toEqual({
      x: d.x + d.w - Math.round(d.w / 2),
      y: d.y,
      w: Math.round(d.w / 2),
      h: d.h,
    })
    expect(markOf(laid, room, { side: 'top', on: null })).toEqual({ x: 0, y: 0, w: 1201, h: 200 })
    expect(markOf(laid, room, { side: 'top', on: 'gone' })).toBeNull()
  })

  it('is marked no higher than what will be there', () => {
    const d = boxOf(laid, 'd')
    expect(markOf(laid, room, { side: 'bottom', on: 'd' }, 60)).toEqual({ ...d, y: d.y + d.h - 60, h: 60 })
    expect(markOf(laid, room, { side: 'top', on: null }, 60)).toEqual({ x: 0, y: 0, w: 1201, h: 60 })
    expect(markOf(laid, room, { side: 'left', on: 'd' }, 60)?.h).toBe(d.h)
  })
})
