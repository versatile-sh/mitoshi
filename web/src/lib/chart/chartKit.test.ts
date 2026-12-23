import { describe, expect, it } from 'vite-plus/test'
import {
  axisLabel,
  barPath,
  barWidth,
  bucketTitle,
  bucketAt,
  floorTo,
  niceScale,
  placeTicks,
  strokeOf,
  slotTicks,
  timeTicks,
  xScale,
  yScale,
  zoneOffset,
  type Axis,
} from './chartKit'

describe('niceScale', () => {
  it.each([
    [83, 'seconds', 0, [0, 30, 60, 90]],
    [7, 'seconds', 0, [0, 2, 4, 6, 8]],
    [0, 'percent', 10, [0, 5, 10]],
    [33, 'percent', 10, [0, 10, 20, 30, 40]],
    [100, 'percent', 10, [0, 25, 50, 75, 100]],
    [0.19, 'usd', 0, [0, 0.05, 0.1, 0.15, 0.2]],
    [3, 'count', 0, [0, 1, 2, 3]],
    [0, 'count', 0, [0, 1, 2]],
  ] as const)('peak %d of %s from floor %d reads %j', (peak, kind, floor, want) => {
    expect(niceScale(peak, kind, floor).ticks).toEqual(want)
  })

  it('always carries a zero baseline and three to five lines', () => {
    for (const kind of ['seconds', 'percent', 'usd', 'count'] as const) {
      for (const peak of [0, 0.4, 1, 6, 47, 130, 999, 86_000, 1_500_000]) {
        const { ticks, top } = niceScale(peak, kind, 0)
        expect(ticks[0]).toBe(0)
        expect(ticks.length).toBeGreaterThanOrEqual(3)
        expect(ticks.length).toBeLessThanOrEqual(kind === 'percent' ? 5 : 6)
        expect(top).toBeGreaterThanOrEqual(Math.min(peak, kind === 'percent' ? 100 : peak))
      }
    }
  })

  it('never goes past 100 percent', () => {
    expect(niceScale(100, 'percent', 0).top).toBe(100)
  })
})

describe('axisLabel', () => {
  it('uses short readable labels', () => {
    expect(axisLabel('seconds', 0)).toBe('0')
    expect(axisLabel('seconds', 90)).toBe('1m 30s')
    expect(axisLabel('seconds', 172_800, 43_200)).toBe('48h')
    expect(axisLabel('seconds', 172_800, 86_400)).toBe('2d')
    expect(axisLabel('percent', 25)).toBe('25%')
    expect(axisLabel('usd', 0)).toBe('$0')
    expect(axisLabel('usd', 0.15)).toBe('$0.15')
    expect(axisLabel('count', 4)).toBe('4')
    expect(axisLabel('count', 2500)).toBe('2,500')
    expect(axisLabel('count', 12_500)).toBe('12.5K')
    expect(axisLabel('count', 2_000_000)).toBe('2M')
  })
})

describe('zone alignment', () => {
  const noon = Date.parse('2026-12-18T12:00:00Z')

  it('reads the offset of a zone', () => {
    expect(zoneOffset(noon, 'UTC')).toBe(0)
    expect(zoneOffset(noon, 'Asia/Tokyo')).toBe(9 * 3_600_000)
    expect(zoneOffset(noon, 'America/New_York')).toBe(-5 * 3_600_000)
  })

  it('floors to the wall clock of the zone', () => {
    expect(floorTo(noon, 86_400_000, 'UTC')).toBe(Date.parse('2026-12-18T00:00:00Z'))
    expect(floorTo(noon, 86_400_000, 'Asia/Tokyo')).toBe(Date.parse('2026-12-17T15:00:00Z'))
    expect(floorTo(Date.parse('2026-12-18T12:20:00Z'), 1_800_000, 'UTC')).toBe(
      Date.parse('2026-12-18T12:00:00Z'),
    )
  })
})

describe('timeTicks', () => {
  const from = Date.parse('2026-12-17T14:00:00Z')
  const to = from + 24 * 3_600_000

  it('picks round steps wide enough for their labels', () => {
    const ticks = timeTicks(from, to, 400, 'UTC')
    expect(ticks.length).toBeGreaterThanOrEqual(3)
    const gaps = ticks.slice(1).map((t, i) => ((t.t - (ticks[i]?.t ?? 0)) / (to - from)) * 400)
    for (const g of gaps) expect(g).toBeGreaterThanOrEqual(6 * 6.6)
    expect(ticks.every((t) => (t.t / 3_600_000) % 1 === 0)).toBe(true)
  })

  it('marks the start of a day with its date', () => {
    const ticks = timeTicks(from, to, 400, 'UTC')
    const midnight = ticks.find((t) => t.t === Date.parse('2026-12-18T00:00:00Z'))
    expect(midnight?.major).toBe(true)
    expect(midnight?.label).toBe('Dec 18')
    expect(ticks.find((t) => !t.major)?.label).toMatch(/^\d\d:\d\d$/)
  })

  it('thins out on a narrow plot', () => {
    expect(timeTicks(from, to, 160, 'UTC').length).toBeLessThan(timeTicks(from, to, 600, 'UTC').length)
  })

  it('labels days for a month', () => {
    const month = timeTicks(to - 30 * 86_400_000, to, 400, 'UTC')
    expect(month.every((t) => t.major)).toBe(true)
    expect(month.length).toBeGreaterThanOrEqual(3)
  })

  it('is empty without a span or a width', () => {
    expect(timeTicks(from, from, 400, 'UTC')).toEqual([])
    expect(timeTicks(from, to, 0, 'UTC')).toEqual([])
  })
})

describe('slotTicks', () => {
  const day = 86_400_000
  const from = Date.parse('2026-12-22T00:00:00Z')
  const names = (days: number, width: number, zone: string): string[] =>
    slotTicks({ from, to: from + days * day }, day, width, zone).map((t) => t.label)

  it('names every day of a short range, never an hour', () => {
    expect(names(2, 900, 'UTC')).toEqual(['Dec 22', 'Dec 23'])
  })

  it('keeps the name of a day that was cut in another zone', () => {
    expect(names(2, 900, 'America/Sao_Paulo')).toEqual(['Dec 22', 'Dec 23'])
    expect(names(2, 900, 'Asia/Tokyo')).toEqual(['Dec 22', 'Dec 23'])
  })

  it('stands in the middle of its slot', () => {
    const [first] = slotTicks({ from, to: from + 2 * day }, day, 900, 'UTC')
    expect(first?.t).toBe(from + day / 2)
  })

  it('leaves names out evenly when there is no room, and keeps the newest', () => {
    const thin = names(14, 400, 'UTC')
    expect(thin.at(-1)).toBe('Jan 4')
    expect(thin.length).toBeLessThan(14)
    expect(thin.at(-2)).toBe('Jan 2')
  })

  it('names a slot of a week by its first day', () => {
    const weeks = slotTicks({ from, to: from + 14 * day }, 7 * day, 900, 'UTC')
    expect(weeks.map((t) => t.label)).toEqual(['Dec 22', 'Dec 29'])
  })
})

describe('bucketTitle', () => {
  const day = 86_400_000
  const from = Date.parse('2026-12-22T00:00:00Z')

  it('names a day that was cut in another zone by its own name', () => {
    expect(bucketTitle(from, from + day, day, 'America/Sao_Paulo')).toBe('Dec 22')
  })

  it('names the first and the last day of a week', () => {
    expect(bucketTitle(from, from + 7 * day, 7 * day, 'UTC')).toBe('Dec 22 to Dec 28')
  })
})

describe('placeTicks', () => {
  const ticks = [
    { t: 0, label: '00:00', major: false },
    { t: 1, label: '00:30', major: false },
    { t: 2, label: '01:00', major: false },
  ]

  it('keeps labels inside the plot and apart from each other', () => {
    const placed = placeTicks(ticks, (t) => 10 + t * 30, 120)
    expect(placed.length).toBeLessThan(ticks.length)
    for (const p of placed) {
      expect(p.left).toBeGreaterThanOrEqual(0)
      expect(p.left + p.label.length * 6.6).toBeLessThanOrEqual(120 + 0.001)
    }
    for (let i = 1; i < placed.length; i++) {
      const prev = placed[i - 1]
      const cur = placed[i]
      expect((cur?.left ?? 0) - ((prev?.left ?? 0) + (prev?.label.length ?? 0) * 6.6)).toBeGreaterThan(0)
    }
  })
})

describe('plot geometry', () => {
  const axis: Axis = { from: 1000, to: 2000 }
  const plot = { w: 408, h: 190 }

  it('maps time into the padded width and values into the padded height', () => {
    const xs = xScale(axis, plot)
    expect(xs(1000)).toBe(8)
    expect(xs(2000)).toBe(400)
    const ys = yScale(40, plot)
    expect(ys(0)).toBe(182)
    expect(ys(40)).toBe(10)
    expect(ys(80)).toBe(10)
  })

  it('finds the bucket under the pointer and clamps to the plot', () => {
    expect(bucketAt(8, axis, 100, plot, 10)).toBe(0)
    expect(bucketAt(204, axis, 100, plot, 10)).toBe(5)
    expect(bucketAt(-30, axis, 100, plot, 10)).toBe(0)
    expect(bucketAt(900, axis, 100, plot, 10)).toBe(9)
    expect(bucketAt(50, axis, 100, plot, 0)).toBe(-1)
  })

  it('caps a bar and keeps a gap between neighbours', () => {
    expect(barWidth(200)).toBe(24)
    expect(barWidth(10)).toBe(8)
    expect(barWidth(2)).toBe(3)
    expect(barWidth(600, true)).toBe(576)
    expect(barWidth(10, true)).toBe(8)
  })
})

describe('barPath', () => {
  it('is square at the baseline and rounded at the data end', () => {
    expect(barPath(10, 20, 12, 100)).toBe(
      'M10.0,100.0V24.0Q10.0,20.0 14.0,20.0H18.0Q22.0,20.0 22.0,24.0V100.0Z',
    )
  })

  it('shrinks the radius of a short bar', () => {
    expect(barPath(0, 98, 12, 100)).toContain('V100.0Q0.0,98.0')
  })
})

const p = (x: number): { x: number; y: number } => ({ x, y: x })

describe('strokeOf', () => {
  it('bridges empty intervals without shifting samples or extending either end', () => {
    const { path, lone } = strokeOf([null, p(1), p(2), null, p(4), null, null, p(7), null])
    expect(path).toBe('M1.0,1.0C1.3,1.3,1.7,1.7,2.0,2.0C2.7,2.7,3.3,3.3,4.0,4.0C5.0,5.0,6.0,6.0,7.0,7.0')
    expect(lone).toEqual([])
  })

  it('only uses a lone marker when the entire series has one sample', () => {
    expect(strokeOf([null, p(2), null])).toEqual({ path: '', lone: [p(2)] })
  })

  it('draws nothing for no data', () => {
    expect(strokeOf([null, null])).toEqual({ path: '', lone: [] })
  })
})
