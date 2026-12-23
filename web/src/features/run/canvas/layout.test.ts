import { describe, expect, it } from 'vite-plus/test'
import { layoutOf, type Layout, type Size } from './layout'

const GAPS = { across: 80, down: 16, beside: 28 }

const box = (id: string, height = 52, width = 264): Size => ({ id, width, height })
const link = (from: string, to: string) => ({ from, to })

const at = (l: Layout, id: string) => {
  const b = l.boxes.get(id)
  if (!b) throw new Error(`no ${id}`)
  return b
}

const overlaps = (l: Layout): string[] => {
  const all = [...l.boxes.values()]
  return all.flatMap((a, i) =>
    all
      .slice(i + 1)
      .filter(
        (b) => a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height,
      )
      .map((b) => `${a.id}/${b.id}`),
  )
}

describe('the layout of a canvas', () => {
  it('is empty with no box', () => {
    expect(layoutOf([], [], GAPS)).toEqual({ boxes: new Map(), wires: [], width: 0, height: 0 })
  })

  it('puts one box at the corner', () => {
    const l = layoutOf([box('a')], [], GAPS)
    expect(at(l, 'a')).toMatchObject({ x: 0, y: 0 })
    expect([l.width, l.height]).toEqual([264, 52])
  })

  it('puts a box after everything it waits for, by the longest way', () => {
    const l = layoutOf(
      [box('a'), box('b'), box('c'), box('d')],
      [link('a', 'b'), link('b', 'c'), link('a', 'd'), link('c', 'd')],
      GAPS,
    )
    expect(['a', 'b', 'c', 'd'].map((id) => at(l, id).x)).toEqual([0, 344, 688, 1032])
  })

  it('stands a box in the middle of what it feeds', () => {
    const l = layoutOf([box('a'), box('b'), box('c')], [link('a', 'b'), link('a', 'c')], GAPS)
    const middle = (id: string) => at(l, id).y + at(l, id).height / 2
    expect(middle('a')).toBeCloseTo((middle('b') + middle('c')) / 2, 0)
  })

  it('never lets two boxes touch, whatever their size', () => {
    const boxes = Array.from({ length: 40 }, (_, i) => box(`j${i}`, 52 + (i % 5) * 40))
    const links = boxes.slice(8).map((b, i) => link(`j${i % 8}`, b.id))
    expect(overlaps(layoutOf(boxes, links, GAPS))).toEqual([])
  })

  it('leads a long link past the boxes on its way instead of behind them', () => {
    const l = layoutOf(
      [box('a'), box('b'), box('c'), box('z')],
      [link('a', 'b'), link('b', 'c'), link('a', 'z'), link('z', 'c')],
      GAPS,
    )
    expect(l.wires).toHaveLength(4)
    const long = layoutOf(
      [box('a'), box('b'), box('c')],
      [link('a', 'b'), link('b', 'c'), link('a', 'c')],
      GAPS,
    )
    expect(long.wires.map((w) => w.id)).toEqual(['a>b', 'b>c', 'a>~c@1', '~c@1>c'])
    expect(long.wires[2]).toMatchObject({ to: 'c', from: new Set(['a']) })
  })

  it('wraps a stage that is too tall for a screen and joins the links that go to the same box', () => {
    const many = Array.from({ length: 30 }, (_, i) => box(`j${i}`))
    const l = layoutOf(
      [...many, box('end')],
      many.map((b) => link(b.id, 'end')),
      GAPS,
    )
    const columns = new Set(many.map((b) => at(l, b.id).x))
    expect(columns.size).toBeGreaterThan(1)
    expect(l.height).toBeLessThan(30 * 68)
    expect(overlaps(l)).toEqual([])
    expect(at(l, 'end').x).toBeGreaterThan(Math.max(...columns))
    const last = l.wires.filter((w) => w.id.endsWith('>end'))
    expect(new Set(last.flatMap((w) => [...w.from])).size).toBe(30)
    expect(last.length).toBeLessThan(30)
  })

  it('leaves a stage that fits in one column', () => {
    const few = Array.from({ length: 9 }, (_, i) => box(`j${i}`))
    expect(new Set([...layoutOf(few, [], GAPS).boxes.values()].map((b) => b.x)).size).toBe(1)
  })

  it('gives a wide box its room', () => {
    const l = layoutOf([box('a'), box('m', 300, 792), box('z')], [link('a', 'm'), link('m', 'z')], GAPS)
    expect(at(l, 'z').x - (at(l, 'm').x + 792)).toBe(GAPS.across)
  })

  it('stays quick with 300 jobs', () => {
    const boxes = Array.from({ length: 300 }, (_, i) => box(`j${i}`))
    const links = boxes.slice(30).map((b, i) => link(`j${i}`, b.id))
    const start = performance.now()
    layoutOf(boxes, links, GAPS)
    expect(performance.now() - start).toBeLessThan(400)
  })

  it('is never taller than its tallest stage, wherever the boxes would like to stand', () => {
    const l = layoutOf(
      [box('a', 200), box('b', 52), box('c', 52), box('d', 200), box('e', 52)],
      [link('a', 'c'), link('b', 'd'), link('b', 'e'), link('c', 'd')],
      GAPS,
    )
    expect(l.height).toBeLessThanOrEqual(200 + 16 + 52 + 16 + 6)
    expect(overlaps(l)).toEqual([])
  })

  it('survives a loop', () => {
    expect(layoutOf([box('a'), box('b')], [link('a', 'b'), link('b', 'a')], GAPS).boxes.size).toBe(2)
  })
})

describe('the layout for a narrow screen', () => {
  const boxes = [
    box('a'),
    ...Array.from({ length: 6 }, (_, i) => box(`b${i}`, 52 + i * 20)),
    box('c', 160),
    box('d', 90),
  ]
  const links = [...Array.from({ length: 6 }, (_, i) => link('a', `b${i}`)), link('b0', 'c'), link('b1', 'd')]

  it('runs from top to bottom', () => {
    const l = layoutOf(boxes, links, GAPS, 'down')
    for (const { from, to } of links)
      expect(at(l, to).y).toBeGreaterThanOrEqual(at(l, from).y + at(l, from).height + GAPS.beside)
    expect(overlaps(l)).toEqual([])
  })

  it('keeps the size of every box and stays much narrower', () => {
    const l = layoutOf(boxes, links, GAPS, 'down')
    for (const b of boxes) expect(at(l, b.id)).toMatchObject({ width: b.width, height: b.height })
    for (const b of l.boxes.values()) expect(b.x + b.width).toBeLessThanOrEqual(l.width)
    expect(l.width).toBeLessThan(4 * 264)
  })

  it('leads its links down', () => {
    const l = layoutOf([box('a'), box('b')], [link('a', 'b')], GAPS, 'down')
    expect(l.wires.map((w) => w.path)).toEqual(['M132 52C132 92 132 92 132 132'])
  })
})
