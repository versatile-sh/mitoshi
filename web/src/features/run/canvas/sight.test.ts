import { describe, expect, it } from 'vite-plus/test'
import { fitSight, heldSight, pivotOf, sightOf, slideSight, ticksIn, zoomOfSight, zoomSight } from './sight'

const reach = { span: 600, width: 1016 }

const xOf = (s: { from: number; px: number }, t: number): number => (t - s.from) * s.px

describe('fitSight', () => {
  it('shows the whole run between two margins of 8 px', () => {
    const s = fitSight(reach)
    expect(xOf(s, 0)).toBeCloseTo(8)
    expect(xOf(s, 600)).toBeCloseTo(1008)
    expect(zoomOfSight(s, reach)).toBe(1)
  })

  it('shows a run of a moment as well as one of a day', () => {
    for (const span of [0, 1, 86_400]) {
      const s = fitSight({ span, width: 400 })
      expect(xOf(s, span)).toBeLessThanOrEqual(400)
      expect(Number.isFinite(s.px)).toBe(true)
    }
  })
})

describe('zoomSight', () => {
  it('leaves the moment under the pointer where it is', () => {
    const s = zoomSight(fitSight(reach), 500, 3, reach)
    const t = fitSight(reach).from + 500 / fitSight(reach).px
    expect(xOf(s, t)).toBeCloseTo(500)
    expect(zoomOfSight(s, reach)).toBeCloseTo(3)
  })

  it('goes down to single seconds and never further out than the whole run', () => {
    const far = zoomSight(fitSight(reach), 500, 1e6, reach)
    expect(far.px).toBe(96)
    expect(zoomSight(far, 500, 1e-6, reach)).toEqual(fitSight(reach))
  })
})

describe('slideSight', () => {
  it('follows the hand and stops at both ends of the run', () => {
    const s = zoomSight(fitSight(reach), 500, 4, reach)
    expect(xOf(slideSight(s, 30, reach), s.from)).toBeCloseTo(30)
    expect(xOf(slideSight(s, 1e6, reach), 0)).toBeCloseTo(8)
    expect(xOf(slideSight(s, -1e6, reach), 600)).toBeCloseTo(1008)
  })

  it('does not move when everything is in sight', () => {
    expect(slideSight(fitSight(reach), 200, reach)).toEqual(fitSight(reach))
  })
})

describe('heldSight', () => {
  it('shows the whole run again when the panel became wider than the sight', () => {
    const s = zoomSight(fitSight(reach), 0, 1.2, reach)
    const wide = { span: 600, width: 4000 }
    expect(heldSight(s, wide)).toEqual(fitSight(wide))
  })
})

describe('sightOf', () => {
  const close = zoomSight(fitSight(reach), 8, 10, reach)

  it('stays when the stretch is in sight, also when it is wider than the screen', () => {
    expect(sightOf(close, 10, 20, reach)).toBe(close)
    expect(sightOf(close, 0, 600, reach)).toBe(close)
  })

  it('moves to a stretch that is out of sight, a little after the left edge', () => {
    const s = sightOf(close, 300, 310, reach)
    expect(xOf(s, 300)).toBeCloseTo(reach.width * 0.15)
    expect(s.px).toBe(close.px)
  })
})

describe('pivotOf', () => {
  it('is the middle of the picked job as far as it is in sight', () => {
    expect(pivotOf({ from: 0, to: 100 }, { from: 40, to: 60 }, [])).toBe(50)
    expect(pivotOf({ from: 50, to: 100 }, { from: 0, to: 70 }, [])).toBe(60)
  })

  it('is where half of the steps in sight have started when nothing is picked there', () => {
    expect(pivotOf({ from: 0, to: 100 }, null, [5, 90, 8, 7, 300])).toBe(8)
    expect(pivotOf({ from: 0, to: 100 }, { from: 200, to: 300 }, [5])).toBe(5)
  })

  it('is the middle of the sight when nothing starts in it', () => {
    expect(pivotOf({ from: 20, to: 40 }, null, [5, 90])).toBe(30)
  })
})

describe('ticksIn', () => {
  it('writes round moments with room for their names', () => {
    expect(ticksIn(0, 600, 1)).toEqual([0, 120, 240, 360, 480, 600])
    expect(ticksIn(60, 70, 96)).toEqual([60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 70])
  })

  it('never starts before the run and stays sparse for a run of days', () => {
    expect(ticksIn(-5, 1, 96)).toEqual([0, 1])
    expect(ticksIn(0, 600_000, 0.001).length).toBeLessThan(12)
  })
})
