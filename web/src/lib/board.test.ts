import { describe, expect, it } from 'vite-plus/test'
import {
  asSeen,
  atEdge,
  beside,
  boardOf,
  edgeOf,
  figuresIn,
  folded,
  freeId,
  heightened,
  isAlike,
  isSplit,
  isWithin,
  lined,
  MAX_PANES,
  moved,
  neighbour,
  paneOf,
  panesOf,
  partWith,
  placed,
  readBoard,
  rectsOf,
  scaled,
  sharesOf,
  sizedShort,
  snapped,
  swapped,
  tidy,
  without,
  withoutHidden,
  type Dir,
  type Node,
  type Pane,
  type Share,
  type Split,
} from './board'

const pane = (id: string, size = 1, more: Partial<Pane> = {}): Pane => ({ id, panel: 'runs', size, ...more })
const figure = (id: string, size = 1): Pane => ({ id, panel: 'figure', size })
const isFigure = (p: Pane): boolean => p.panel === 'figure'
const alike = (a: Node, b: Node): boolean => isAlike(a, b, isFigure)
const split = (dir: Dir, parts: Node[], size = 1): Split => ({ dir, size, parts })
const row = (parts: Node[], size = 1): Split => split('row', parts, size)
const column = (parts: Node[], size = 1): Split => split('column', parts, size)

const shape = (n: Node | null): string => {
  if (n === null) return ''
  if (!isSplit(n)) return n.folded ? `(${n.id})` : n.id
  return `[${n.parts.map(shape).join(n.dir === 'row' ? ' | ' : ' / ')}]`
}

const sizes = (n: Node | null): number[] =>
  n !== null && isSplit(n) ? n.parts.map((p) => Math.round(p.size * 1000) / 1000) : []

const tallIn = (n: Node | null): string[] =>
  n === null ? [] : [...(n.tall ? [shape(n)] : []), ...(isSplit(n) ? n.parts.flatMap(tallIn) : [])]

const figuresOver = (size: number, tall?: true): Node =>
  column([{ ...row([figure('a')], size), ...(tall ? { tall } : {}) }, pane('b', 1 - size)])

const heightsIn = (n: Node): number[] => sharesOf(n, isFigure).map((s) => s.height ?? 0)

const area = (n: Node): number => [...rectsOf(n).values()].reduce((all, r) => all + r.w * r.h, 0)

describe('a board', () => {
  const thirds = row([pane('a', 1 / 3), pane('b', 1 / 3), pane('c', 1 / 3)])

  it('is read from left to right and from top to bottom', () => {
    const n = column([row([pane('a', 0.5), pane('b', 0.5)], 0.4), pane('c', 0.6)])
    expect(panesOf(n).map((p) => p.id)).toEqual(['a', 'b', 'c'])
    expect(paneOf(n, 'c')?.size).toBe(0.6)
    expect(paneOf(n, 'x')).toBeUndefined()
    expect(panesOf(null)).toEqual([])
  })

  it('has no empty split, no split of one part and none right inside one of its own direction', () => {
    const n = row([row([pane('a', 0.5), pane('b', 0.5)], 0.6), column([pane('c')], 0.4), column([], 0.2)])
    expect(shape(tidy(n))).toBe('[a | b | c]')
    expect(sizes(tidy(n))).toEqual([0.3, 0.3, 0.4])
    expect(tidy(column([row([])]))).toBeNull()
  })

  it('gives the room of a pane that goes to the ones beside it', () => {
    expect(sizes(without(row([pane('a', 0.5), pane('b', 0.25), pane('c', 0.25)]), 'a'))).toEqual([0.5, 0.5])
    expect(without(pane('a'), 'a')).toBeNull()
    expect(without(null, 'a')).toBeNull()
  })

  it('always covers the whole room', () => {
    let n: Node = pane('p0')
    for (let i = 1; i < MAX_PANES; i += 1) {
      const all = panesOf(n)
      const target = all[(i * 7) % all.length]?.id ?? ''
      const side = (['left', 'bottom', 'right', 'top'] as const)[i % 4] ?? 'left'
      n = i % 5 === 0 ? atEdge(n, side, pane(`p${i}`)) : beside(n, target, side, pane(`p${i}`))
      expect(area(n)).toBeCloseTo(1, 6)
    }
    expect(panesOf(n)).toHaveLength(MAX_PANES)
  })

  it('puts a new pane beside another, which gives half of its room', () => {
    const n = row([pane('a', 0.6), pane('b', 0.4)])
    const below = beside(n, 'a', 'bottom', pane('x'))
    expect(shape(below)).toBe('[[a / x] | b]')
    expect(rectsOf(below).get('x')).toEqual({ x: 0, y: 0.5, w: 0.6, h: 0.5 })
    expect(rectsOf(beside(pane('a'), 'a', 'left', pane('x'))).get('x')).toEqual({ x: 0, y: 0, w: 0.5, h: 1 })
    expect(sizes(beside(n, 'a', 'right', pane('x')))).toEqual([0.3, 0.3, 0.4])
    expect(shape(beside(n, 'a', 'left', pane('x')))).toBe('[x | a | b]')
  })

  it('keeps parts of the same size alike when one more joins them', () => {
    expect(sizes(beside(thirds, 'b', 'right', pane('x')))).toEqual([0.25, 0.25, 0.25, 0.25])
  })

  it('puts a pane along a whole edge', () => {
    expect(shape(atEdge(thirds, 'top', pane('x')))).toBe('[x / [a | b | c]]')
    expect(sizes(atEdge(thirds, 'top', pane('x'), 0.25))).toEqual([0.25, 0.75])
    expect(shape(atEdge(null, 'left', pane('x')))).toBe('x')
  })
})

describe('a pane that is moved', () => {
  const n = column([row([pane('a', 0.25), pane('b', 0.5), pane('c', 0.25)], 0.4), pane('d', 0.6)])

  it('keeps its size inside its own row', () => {
    const next = moved(n, 'b', { side: 'left', on: 'a' })
    expect(shape(next)).toBe('[[b | a | c] / d]')
    expect(paneOf(next, 'b')?.size).toBe(0.5)
  })

  it('leaves its row when it lands beside another part of the board', () => {
    expect(shape(moved(n, 'a', { side: 'right', on: 'd' }))).toBe('[[b | c] / [d | a]]')
    expect(shape(moved(n, 'd', { side: 'left', on: null }))).toBe('[d | a | b | c]')
  })

  it('changes nothing on itself or without a place', () => {
    expect(moved(n, 'a', { side: 'left', on: 'a' })).toBe(n)
    expect(moved(n, 'x', { side: 'left', on: 'a' })).toBe(n)
    const alone = pane('a')
    expect(moved(alone, 'a', { side: 'left', on: null })).toBe(alone)
  })

  it('can take the place of another, with the size of that place', () => {
    const next = swapped(n, 'a', 'd')
    expect(shape(next)).toBe('[[d | b | c] / a]')
    expect(paneOf(next, 'a')?.size).toBe(0.6)
    expect(swapped(n, 'a', 'x')).toBe(n)
  })
})

describe('the size of a pane', () => {
  const n = row([pane('a', 0.5), column([pane('b', 0.5), pane('c', 0.5)], 0.25), pane('d', 0.25)])

  it('moves with the line beside it and leaves the others alone', () => {
    const next = lined(n, [], [0, 1], 0.8)
    expect(sizes(next)).toEqual([0.6, 0.15, 0.25])
    expect(sizes(lined(n, [], [1, 2], 2))).toEqual([0.5, 0.5, 0])
    expect(lined(n, [], [2, 3], 0.5)).toEqual(n)
    expect(area(next)).toBeCloseTo(1, 6)
  })

  it('moves inside a split of a split', () => {
    const next = lined(n, [1], [0, 1], 0.25)
    expect(paneOf(next, 'b')?.size).toBe(0.25)
    expect(paneOf(next, 'c')?.size).toBe(0.75)
  })

  it('starts from what is on the screen, not from what was asked for', () => {
    expect(sizes(asSeen(n, [], [300, 100, 100]))).toEqual([0.6, 0.2, 0.2])
    expect(asSeen(n, [], [0, 0, 0])).toEqual(n)
  })

  it('keeps the size a folded pane opens with', () => {
    const shut = row([pane('a', 0.5), pane('b', 0.25, { folded: true }), pane('c', 0.25)])
    expect(sizes(asSeen(shut, [], [300, 40, 300]))).toEqual([0.375, 0.25, 0.375])
  })

  it('grows and shrinks in both directions', () => {
    const next = scaled(n, 'b', 1.5)
    expect(sizes(next)).toEqual([0.444, 0.333, 0.222])
    expect(paneOf(next, 'b')?.size).toBeCloseTo(0.6, 6)
    expect(area(next)).toBeCloseTo(1, 6)
  })

  it('has a line to pull in each direction, the one after it before the one before it', () => {
    expect(edgeOf(n, 'b', 'row')).toEqual({ path: [], index: 1, after: true })
    expect(edgeOf(n, 'd', 'row')).toEqual({ path: [], index: 1, after: false })
    expect(edgeOf(n, 'c', 'column')).toEqual({ path: [1], index: 0, after: false })
    expect(edgeOf(n, 'a', 'column')).toBeNull()
    expect(edgeOf(pane('a'), 'a', 'row')).toBeNull()
  })

  it('snaps to the nearest place in reach', () => {
    expect(snapped(0.34, [0.25, 1 / 3, 0.5], 0.02)).toBe(1 / 3)
    expect(snapped(0.4, [0.25, 1 / 3, 0.5], 0.02)).toBe(0.4)
  })
})

describe('figures alone in a column', () => {
  const figures = row([figure('a', 0.5), figure('b', 0.5)], 0.16)
  const n = column([figures, pane('c', 0.84)])
  const given = column([{ ...figures, tall: true }, pane('c', 0.84)])
  const one = without(given, 'a') ?? n

  it('are found where an open panel beside them holds more', () => {
    expect(figuresIn(n, isFigure)).toEqual([0])
    expect(figuresIn(column([figures, figure('c', 0.84)]), isFigure)).toEqual([])
    expect(figuresIn(column([figures, pane('c', 0.84, { folded: true })]), isFigure)).toEqual([])
    expect(figuresIn(row([figure('a', 0.5), pane('c', 0.5)]), isFigure)).toEqual([])
  })

  it('have the height that somebody gave their place, whatever stands there', () => {
    expect(tallIn(heightened(n, [], new Map([[0, true]])))).toEqual(['[a | b]'])
    expect(tallIn(heightened(given, [], new Map([[0, false]])))).toEqual([])
    expect(tallIn(one)).toEqual(['b'])
    expect(tallIn(beside(one, 'b', 'right', figure('x')))).toEqual(['[b | x]'])
    expect(tallIn(swapped(one, 'b', 'c'))).toEqual(['c'])
  })

  it('take no height along to another place', () => {
    expect(tallIn(moved(one, 'b', { side: 'right', on: 'c' }))).toEqual([])
    expect(tallIn(moved(one, 'b', { side: 'bottom', on: null }))).toEqual([])
  })

  it('are found again by a panel among them', () => {
    expect(partWith(n, [], 'b')).toBe(0)
    expect(partWith(n, [0], 'b')).toBe(1)
    expect(partWith(n, [1], 'c')).toBe(-1)
    expect(partWith(n, [], 'gone')).toBe(-1)
  })
})

describe('a folded pane', () => {
  const n = row([pane('a', 0.5), pane('b', 0.5)])

  it('opens again as it was', () => {
    const shut = folded(n, 'a', true)
    expect(shape(shut)).toBe('[(a) | b]')
    expect(folded(shut, 'a', false)).toEqual(n)
  })

  it('is never the last open one', () => {
    expect(shape(folded(folded(n, 'a', true), 'b', true))).toBe('[a | (b)]')
    expect(shape(without(folded(n, 'a', true), 'b'))).toBe('a')
  })
})

describe('the pane beside another', () => {
  const n = column([row([pane('a', 0.3), pane('b', 0.7)], 0.4), row([pane('c', 0.5), pane('d', 0.5)], 0.6)])

  it('is the one with the longest common edge', () => {
    expect(neighbour(n, 'b', 'bottom')).toBe('d')
    expect(neighbour(n, 'a', 'bottom')).toBe('c')
    expect(neighbour(n, 'd', 'top')).toBe('b')
    expect(neighbour(n, 'a', 'right')).toBe('b')
    expect(neighbour(n, 'a', 'left')).toBeUndefined()
    expect(neighbour(n, 'x', 'left')).toBeUndefined()
  })
})

describe('a new pane', () => {
  it('ends the row of figures when it is one', () => {
    const n = column([row([figure('a', 0.5), figure('b', 0.5)], 0.2), pane('c', 0.8)])
    const next = placed(n, figure('x'), isFigure)
    expect(shape(next)).toBe('[[a | b | x] / c]')
    expect(paneOf(next, 'x')?.size).toBeCloseTo(1 / 3, 6)
    expect(shape(placed(pane('c'), figure('x'), isFigure))).toBe('[x / c]')
  })

  it('takes half of the largest pane otherwise', () => {
    const n = column([
      row([figure('a', 0.5), figure('b', 0.5)], 0.2),
      row([pane('c', 0.7), pane('d', 0.3)], 0.8),
    ])
    expect(shape(placed(n, pane('x'), isFigure))).toBe('[[a | b] / [c | x | d]]')
    expect(shape(placed(null, pane('x'), isFigure))).toBe('x')
    expect(shape(placed(figure('a'), pane('x'), isFigure))).toBe('[a / x]')
  })

  it('gets the first free name', () => {
    const n = row([pane('runs-1', 0.5), pane('runs-3', 0.5)])
    expect(freeId(n, 'runs')).toBe('runs-2')
    expect(freeId(null, 'my-extension:slowest')).toBe('my-extension-slowest-1')
  })
})

describe('the board of an operator', () => {
  it('has the rows and the widths of its 12 columns', () => {
    const n = boardOf(
      [
        { id: 'one', panel: 'figure', span: 4 },
        { id: 'two', panel: 'figure', span: 8 },
        { id: 'runs', panel: 'runs', repo: 'acme/web', span: 6 },
        { id: 'prs', panel: 'prs', span: 3 },
        { id: 'repos', panel: 'repos', span: 12 },
      ],
      isFigure,
    )
    expect(shape(n)).toBe('[[one | two] / [runs | prs] / repos]')
    expect(paneOf(n, 'runs')).toEqual({ id: 'runs', panel: 'runs', repo: 'acme/web', size: 2 / 3 })
    expect(sizes(n)).toEqual([0.13, 0.435, 0.435])
  })

  it('is no board without a panel', () => {
    expect(boardOf([], isFigure)).toBeNull()
  })

  it('gives a row the height it asks for, and the others what is left', () => {
    const n = boardOf(
      [
        { id: 'one', panel: 'figure', span: 12 },
        { id: 'runs', panel: 'runs', span: 6, height: 60 },
        { id: 'prs', panel: 'prs', span: 6 },
        { id: 'repos', panel: 'repos', span: 12 },
      ],
      isFigure,
    )
    expect(sizes(n)).toEqual([0.092, 0.6, 0.308])
  })

  it('keeps every row in sight when the heights ask for more than there is', () => {
    const tall = { panel: 'runs', span: 12, height: 100 }
    const n = boardOf(
      [
        { id: 'a', ...tall },
        { id: 'b', ...tall },
        { id: 'c', panel: 'runs', span: 12 },
      ],
      isFigure,
    )
    expect(sizes(n)).toEqual([0.471, 0.471, 0.059])
  })

  it('gives figures a height only where the configuration has one', () => {
    const one: Share = { id: 'one', panel: 'figure', span: 12 }
    const runs: Share = { id: 'runs', panel: 'runs', span: 12, height: 60 }
    expect(tallIn(boardOf([one, runs], isFigure))).toEqual([])
    expect(tallIn(boardOf([{ ...one, height: 30 }, runs], isFigure))).toEqual(['one'])
  })

  it('puts the rows of a stack in the place of one panel', () => {
    const n = boardOf(
      [
        { id: 'runs', panel: 'runs', span: 8 },
        {
          span: 4,
          stack: [
            { id: 'prs', panel: 'prs', span: 12, height: 25 },
            { id: 'one', panel: 'figure', span: 6 },
            { id: 'two', panel: 'figure', span: 6 },
          ],
        },
      ],
      isFigure,
    )
    expect(shape(n)).toBe('[runs | [prs / [one | two]]]')
  })
})

const rebuilt = (shares: readonly Share[]): Node | null => boardOf(shares, isFigure)

describe('the rows of 12 columns that a board makes', () => {
  it('hold its panels in twelfths of a row, and say the height of each row once', () => {
    const n = column([
      row([pane('a', 1 / 3), pane('b', 1 / 3, { repo: 'acme/web' }), pane('c', 1 / 3)], 0.16),
      pane('d', 0.84),
    ])
    expect(sharesOf(n, isFigure)).toEqual([
      { id: 'a', panel: 'runs', span: 4, height: 16 },
      { id: 'b', panel: 'runs', repo: 'acme/web', span: 4 },
      { id: 'c', panel: 'runs', span: 4 },
      { id: 'd', panel: 'runs', span: 12, height: 84 },
    ])
  })

  it('have a stack where a column stands in a row', () => {
    const n = row([
      pane('a', 0.5),
      column([pane('b', 0.25), row([pane('c', 0.5), pane('d', 0.5)], 0.75)], 0.5),
    ])
    expect(sharesOf(n, isFigure)).toEqual([
      { id: 'a', panel: 'runs', span: 6 },
      {
        span: 6,
        stack: [
          { id: 'b', panel: 'runs', span: 12, height: 25 },
          { id: 'c', panel: 'runs', span: 6, height: 75 },
          { id: 'd', panel: 'runs', span: 6 },
        ],
      },
    ])
    expect(shape(rebuilt(sharesOf(n, isFigure)))).toBe(shape(n))
  })

  it('say no height for figures that have what they need, nor for the only row beside them', () => {
    const figures = row([figure('a', 0.5), figure('b', 0.5)], 0.16)
    expect(heightsIn(column([figures, pane('c', 0.84)]))).toEqual([0, 0, 0])
    expect(heightsIn(column([figures, pane('c', 0.21), pane('d', 0.63)]))).toEqual([0, 0, 25, 75])
    expect(heightsIn(column([{ ...figures, tall: true }, pane('c', 0.84)]))).toEqual([16, 0, 84])
  })

  it('never lose a column or a panel to rounding', () => {
    const odd = row([pane('a', 0.01), pane('b', 0.02), pane('c', 0.97)])
    expect(sharesOf(odd, isFigure).map((s) => s.span)).toEqual([1, 1, 10])
    const sevenths = row(['a', 'b', 'c', 'd', 'e', 'f', 'g'].map((id) => pane(id, 1 / 7)))
    expect(sharesOf(sevenths, isFigure).reduce((all, s) => all + s.span, 0)).toBe(12)
    expect(shape(rebuilt(sharesOf(sevenths, isFigure)))).toBe(shape(sevenths))
  })

  it('give the same board back when its sizes are whole columns and percents', () => {
    const n = column([
      row([pane('a', 0.25), pane('b', 0.75)], 0.4),
      row([pane('c', 0.5), column([pane('d', 0.3), pane('e', 0.7)], 0.5)], 0.6),
    ])
    const figures = row([figure('x', 0.5), figure('y', 0.5)], 0.16)
    for (const one of [n, column([figures, pane('a', 0.42), pane('b', 0.42)])]) {
      const same = rebuilt(sharesOf(one, isFigure))
      expect(same && alike(same, one)).toBe(true)
    }
  })
})

describe('a stored board', () => {
  const stored = {
    dir: 'row',
    size: 1,
    parts: [
      { id: 'a', panel: 'runs', repo: 'acme/web', size: 0.5 },
      {
        dir: 'column',
        size: 0.5,
        parts: [
          { id: 'b', panel: 'cost', size: 0.5, folded: true, tall: true },
          { id: 'c', panel: 'my-extension:slowest', size: 0.5 },
        ],
      },
    ],
  }

  it('comes back as it was', () => {
    expect(readBoard(structuredClone(stored))).toEqual(stored)
    expect(readBoard(JSON.parse(JSON.stringify(readBoard(stored))))).toEqual(stored)
  })

  it('leaves out what cannot be read', () => {
    const odd = {
      dir: 'sideways',
      size: 7,
      parts: [
        { id: 'a', panel: 'runs', repo: '../../etc', size: 0.5 },
        { id: 'a', panel: 'twice', size: 0.5 },
        { id: 'b', panel: '<script>', size: 0.5 },
        { id: 'NO', panel: 'runs', size: 0.5 },
        { id: 'c', panel: 'cost', size: 'wide', folded: 'yes', tall: 1 },
        null,
        7,
      ],
    }
    expect(readBoard(odd)).toEqual({
      dir: 'column',
      size: 1,
      parts: [
        { id: 'a', panel: 'runs', size: 1 / 3 },
        { id: 'c', panel: 'cost', size: 2 / 3 },
      ],
    })
    for (const v of [null, undefined, 'x', 4, [], {}, { parts: [] }, { parts: {} }])
      expect(readBoard(v)).toBeNull()
  })

  it('has an end to its depth and its number of panes', () => {
    let deep: unknown = { id: 'deep', panel: 'runs', size: 1 }
    for (let i = 0; i < 9; i += 1)
      deep = {
        dir: i % 2 ? 'row' : 'column',
        size: 0.5,
        parts: [{ id: `p${i}`, panel: 'runs', size: 0.5 }, deep],
      }
    const read = readBoard(deep)
    expect(read && isWithin(read)).toBe(true)
    expect(panesOf(read).map((p) => p.id)).toEqual(['p8', 'p7', 'p6', 'p5', 'p4', 'p3'])
    const many = {
      dir: 'row',
      size: 1,
      parts: Array.from({ length: 40 }, (_, i) => ({ id: `p${i}`, panel: 'runs', size: 0.1 })),
    }
    expect(panesOf(readBoard(many))).toHaveLength(MAX_PANES)
  })

  it('keeps a panel whose repository the reader may not see, and says so of no other', () => {
    const received = row([pane('a', 0.5, { hidden: true }), pane('b', 0.5, { repo: 'acme/web' })])
    expect(readBoard(JSON.parse(JSON.stringify(received)))).toEqual(received)
    const odd = { id: 'a', panel: 'runs', size: 1, repo: 'acme/web', hidden: true }
    expect(readBoard(odd)).toEqual(pane('a', 1, { repo: 'acme/web' }))
    expect(readBoard({ id: 'a', panel: 'runs', size: 1, hidden: 'yes' })).toEqual(pane('a'))
  })

  it('is refused when it is too deep to be kept', () => {
    let n: Node = pane('a')
    for (let i = 0; i < 7; i += 1)
      n = split(i % 2 ? 'row' : 'column', [pane(`p${i}`, 0.5), { ...n, size: 0.5 }])
    expect(isWithin(n)).toBe(false)
    expect(isWithin(row([pane('a', 0.5), pane('b', 0.5)]))).toBe(true)
  })
})

describe('a board that is stored', () => {
  const thirds = row([pane('a', 1 / 3), pane('b', 1 / 3), pane('c', 1 / 3)])

  it('has short sizes, and reads back as the board it was', () => {
    const stored = sizedShort(thirds)
    expect(sizes(stored)).toEqual([0.333, 0.333, 0.333])
    expect(JSON.stringify(stored)).not.toContain('333333')
    const back = readBoard(JSON.parse(JSON.stringify(stored)))
    expect(back && alike(back, thirds)).toBe(true)
  })

  it('keeps a size that is very small above nothing', () => {
    expect(sizes(sizedShort(row([pane('a', 1e-9), pane('b', 1)])))).not.toContain(NaN)
    expect(sizedShort(pane('a', 1e-9)).size).toBeGreaterThan(0)
  })
})

describe('what a reader may keep of a board', () => {
  it('is every panel that is not hidden, and the others take the room', () => {
    const board = column([
      row([pane('a', 0.5), pane('b', 0.5, { hidden: true })], 0.5),
      pane('c', 0.5, { hidden: true }),
    ])
    expect(withoutHidden(board)).toEqual(pane('a'))
    expect(withoutHidden(null)).toBeNull()
    expect(withoutHidden(pane('a', 1, { hidden: true }))).toBeNull()
  })

  it('keeps a hidden pane that another board still knows the repository of', () => {
    const hidden = (id: string): Pane => pane(id, 0.25, { hidden: true })
    const board = row([pane('a', 0.25), hidden('b'), hidden('c'), hidden('d')])
    const known = row([hidden('b'), pane('c', 0.25, { repo: 'acme/web' }), pane('d', 0.5)])
    expect(panesOf(withoutHidden(board, known)).map((p) => p.id)).toEqual(['a', 'b', 'c'])
  })

  it('is the board itself when nothing is hidden', () => {
    const board = row([pane('a', 0.3), pane('b', 0.7)])
    expect(withoutHidden(board)).toBe(board)
  })
})

describe('two boards', () => {
  const board = row([pane('a', 0.5), pane('b', 0.5)])

  it('are alike when they show the same, whatever their panes are called', () => {
    expect(alike(board, row([pane('x', 0.5), pane('y', 0.500001)]))).toBe(true)
  })

  it('are alike when figures have the height they need, whatever share they had before', () => {
    expect(alike(figuresOver(0.1), figuresOver(0.3))).toBe(true)
    expect(alike(figuresOver(0.1), figuresOver(0.1, true))).toBe(false)
    expect(alike(figuresOver(0.1, true), figuresOver(0.3, true))).toBe(false)
  })

  it('are not alike with another size, repository or a pane that is minimised', () => {
    expect(alike(board, row([pane('a', 0.4), pane('b', 0.6)]))).toBe(false)
    expect(alike(board, row([pane('a', 0.5, { repo: 'acme/web' }), pane('b', 0.5)]))).toBe(false)
    expect(alike(board, row([pane('a', 0.5, { folded: true }), pane('b', 0.5)]))).toBe(false)
    expect(alike(board, column([pane('a', 0.5), pane('b', 0.5)]))).toBe(false)
  })

  it('are not alike when a panel is hidden, or another one is', () => {
    const hidden = row([pane('a', 0.5, { hidden: true }), pane('b', 0.5)])
    expect(alike(board, hidden)).toBe(false)
    expect(alike(hidden, row([pane('c', 0.5, { hidden: true }), pane('b', 0.5)]))).toBe(false)
    expect(alike(hidden, structuredClone(hidden))).toBe(true)
  })
})
