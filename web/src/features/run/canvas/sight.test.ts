import { describe, expect, it } from 'vite-plus/test'
import {
  fitSight,
  heldSight,
  namesOfTicks,
  nextZoom,
  pivotOf,
  pointAt,
  pxOf,
  rowPxOf,
  sightAt,
  sightOf,
  sightOfRow,
  slideSight,
  spotOf,
  startSight,
  ticksIn,
  wordsAt,
  type Reach,
  type Zoom,
} from './sight'

const reach: Reach = { span: 100, width: 1016, rows: 60, row: 40, height: 600, first: 0 }

const many: Reach = { ...reach, rows: 1000 }

const tall = (r: Reach, s: Zoom): number => r.rows * rowPxOf(s, r)

const at = (zoom: number, squeeze = 1, r = reach): [number, number] => {
  const s = heldSight({ zoom, squeeze, from: 0, top: 0 }, r)
  return [pxOf(s, r), rowPxOf(s, r)]
}

describe('the start of a timeline', () => {
  it('has the whole time on the width and rows of their usual height', () => {
    const s = startSight(reach)
    expect(s).toEqual({ zoom: 1, squeeze: 1, from: -0.8, top: 0 })
    expect(pxOf(s, reach)).toBe(10)
    expect(rowPxOf(s, reach)).toBe(40)
  })

  it('lives through a panel without a size', () => {
    const s = startSight({ span: 0, width: 0, rows: 0, row: 40, height: 0, first: 0 })
    expect(Object.values(s).every(Number.isFinite)).toBe(true)
  })
})

describe('everything on one screen', () => {
  it('is the whole time on the width and every row, with nothing left to scroll', () => {
    const s = fitSight(reach)
    expect(pxOf(s, reach)).toBe(10)
    expect(rowPxOf(s, reach)).toBe(10)
    expect(tall(reach, s)).toBeLessThanOrEqual(reach.height)
  })

  it('keeps three pixels for a row of a very large run', () => {
    expect(rowPxOf(fitSight(many), many)).toBe(3)
  })

  it('is the start when the rows already fit', () => {
    const few = { ...reach, rows: 5 }
    expect(fitSight(few)).toEqual(startSight(few))
  })
})

describe('one zoom for both axes', () => {
  it('makes the time narrower and the rows lower on the way out', () => {
    expect(at(1)).toEqual([10, 40])
    expect(at(0.5)).toEqual([5, 20])
  })

  it('ends on the way out at a quarter, or where every row is on the screen', () => {
    expect(at(0)).toEqual([2.5, 10])
    expect(at(0, 1, { ...reach, rows: 5 })).toEqual([2.5, 10])
    expect(at(0, 1, many)).toEqual([2.5, 3])
  })

  it('makes both larger on the way in, then only the time once a row has room for names', () => {
    expect(at(1.5)).toEqual([15, 60])
    expect(at(4)).toEqual([40, 72])
    expect(at(1000)[0]).toBeCloseTo(96)
  })

  it('goes on in both directions from everything on one screen', () => {
    const { squeeze } = fitSight(reach)
    expect(at(1.6, squeeze)).toEqual([16, 16])
    expect(at(0.5, squeeze)).toEqual([5, 5])
    expect(at(0, squeeze)).toEqual([2.5, 3])
  })

  it('leaves the point under the pointer where it is, in time and in the rows', () => {
    const s = { zoom: 2, squeeze: 1, from: 30, top: 900 }
    const spot = { x: 420, y: 250 }
    for (const zoom of [1.4, 2.6, 5]) {
      const next = sightAt(pointAt(s, spot, reach), spot, { zoom, squeeze: 1 }, reach)
      const now = pointAt(next, spot, reach)
      expect(now.at).toBeCloseTo(pointAt(s, spot, reach).at)
      expect(now.row).toBeCloseTo(pointAt(s, spot, reach).row)
    }
  })

  it('comes back to where it was when the same point is held', () => {
    const s = { zoom: 1.5, squeeze: 1, from: 20, top: 700 }
    const spot = { x: 300, y: 200 }
    const point = pointAt(s, spot, reach)
    const back = sightAt(point, spot, s, reach)
    expect(back.from).toBeCloseTo(20)
    expect(back.top).toBeCloseTo(700)
    expect(spotOf(back, point, reach).x).toBeCloseTo(300)
  })

  it('stops at the start on its way in and out', () => {
    expect(nextZoom(1, 1)).toBeCloseTo(1.6)
    expect(nextZoom(1, -1)).toBeCloseTo(0.625)
    expect(nextZoom(0.8, 1)).toBe(1)
    expect(nextZoom(1.3, -1)).toBe(1)
    expect(nextZoom(1.001, -1)).toBeCloseTo(0.625)
  })
})

describe('a sight on a timeline', () => {
  it('never shows an empty panel beyond the run', () => {
    const s = { zoom: 2, squeeze: 1, from: 40, top: 100 }
    expect(slideSight(s, 5000, 5000, reach)).toMatchObject({ from: -0.4, top: 0 })
    const end = slideSight(s, -5000, -9000, reach)
    expect(end.from + reach.width / pxOf(end, reach)).toBeCloseTo(100.4)
    expect(end.top + reach.height).toBeCloseTo(tall(reach, end))
  })

  it('stands at the left once the run is narrower than the panel', () => {
    const s = slideSight({ zoom: 0.5, squeeze: 1, from: 40, top: 0 }, -300, 0, reach)
    expect(s.from * pxOf(s, reach)).toBe(-8)
  })

  it('shows what a page has above the rows at the start and when everything fits', () => {
    const page = { ...reach, first: -200 }
    expect([startSight(page).top, fitSight(page).top]).toEqual([-200, -200])
    expect(slideSight(startSight(page), 0, -9000, page).top).toBe(2400 - 800)
  })

  it('moves only when the time to show is out of it', () => {
    const s = { zoom: 4, squeeze: 1, from: 40, top: 0 }
    expect(sightOf(s, { from: 45, to: 50 }, reach)).toBe(s)
    const moved = sightOf(s, { from: 90, to: 92 }, reach)
    expect(moved.from).toBeLessThan(90)
    expect(moved.from + reach.width / pxOf(moved, reach)).toBeGreaterThan(92)
  })

  it('brings a row in with the least move, from both sides', () => {
    const s = { zoom: 1, squeeze: 1, from: -0.8, top: 400 }
    expect(sightOfRow(s, 12, 13, reach)).toBe(s)
    expect(sightOfRow(s, 5, 6, reach).top).toBe(200)
    expect(sightOfRow(s, 30, 31, reach).top).toBe(640)
  })
})

describe('the point the zoom tools hold', () => {
  const seen = { from: 0, to: 100, top: 10, bottom: 20 }

  it('is the picked job as far as it is in sight', () => {
    expect(pivotOf(seen, { from: 80, to: 200, row: 12 }, [])).toEqual({ at: 90, row: 12 })
  })

  it('is the step in the middle of those in sight when no job is', () => {
    const starts = [
      { at: 5, row: 11 },
      { at: 30, row: 14 },
      { at: 60, row: 15 },
      { at: 31, row: 40 },
    ]
    expect(pivotOf(seen, { from: 80, to: 200, row: 40 }, starts)).toEqual({ at: 30, row: 14 })
    expect(pivotOf(seen, null, [])).toEqual({ at: 50, row: 15 })
  })
})

describe('what a row says', () => {
  it('follows its height', () => {
    expect([40, 30, 29, 16, 15, 10, 9, 3].map((h) => wordsAt(h, false))).toEqual([
      'all',
      'all',
      'line',
      'line',
      'name',
      'name',
      'mark',
      'mark',
    ])
  })

  it('takes a higher row where the name stands above the bars', () => {
    expect([44, 40, 39, 22, 21, 16, 15, 3].map((h) => wordsAt(h, true))).toEqual([
      'all',
      'all',
      'line',
      'line',
      'name',
      'name',
      'mark',
      'mark',
    ])
  })
})

describe('the moments on the axis', () => {
  it('are round and have room for their names', () => {
    expect(ticksIn(0, 100, 10)).toEqual([0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100])
    expect(ticksIn(12.2, 14, 96)).toEqual([13, 14])
  })

  it('go on for a run of many days', () => {
    expect(ticksIn(0, 5_000_000, 0.0002).length).toBeLessThan(20)
  })

  it('all have a name, the last one left of its line where the run ends soon after', () => {
    const names = namesOfTicks([0, 600, 1200], (s) => s / 5, 250)
    expect(names).toEqual([
      { text: '0s', x: 6, anchor: 'start' },
      { text: '10m', x: 126, anchor: 'start' },
      { text: '20m', x: 234, anchor: 'end' },
    ])
  })

  it('have no name where it would lie on the one before', () => {
    const names = namesOfTicks([0, 5400, 7200], (s) => s / 27, 280)
    expect(names.map((n) => n.text)).toEqual(['0s', '1h 30m'])
  })
})
