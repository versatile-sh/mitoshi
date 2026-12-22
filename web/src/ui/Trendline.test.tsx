import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { smoothPath } from '../lib/chart/chartKit'
import { Trendline, trendBars, trendOrigin, trendPoints } from './Trendline'

describe('trendPoints', () => {
  it('keeps gaps on the time axis and scales valid samples into the plot', () => {
    expect(trendPoints([4, null, 10])).toEqual([{ x: 0, y: 22 }, null, { x: 100, y: 2 }])
    expect(trendPoints([0, 0]).map((p) => p?.y)).toEqual([12, 12])
  })
})

describe('trendOrigin', () => {
  const flat = trendPoints([0, 4, 4])

  it('starts every point from its own old height', () => {
    expect(trendOrigin(flat, trendPoints([4, 0, 4]))?.map((p) => p?.y)).toEqual([22, 2, 2])
  })

  it('starts on the old line when the number of points changed', () => {
    const from = trendOrigin(trendPoints([0, 10]), trendPoints([1, 1, 1, 1, 1]))
    expect(from?.map((p) => p?.y)).toEqual([22, 17, 12, 7, 2])
  })

  it('draws at once with nothing on screen or nothing new', () => {
    expect(trendOrigin(null, flat)).toBeNull()
    expect(trendOrigin(flat, trendPoints([0, 4, 4]))).toBeNull()
  })
})

describe('Trendline', () => {
  describe('as a line', () => {
    it('joins separated samples with one stroke and fills the area under it', () => {
      const svg = renderToStaticMarkup(<Trendline label="Wait" values={[null, 1, null, 4, null]} />)
      expect(svg).toContain('d="M25.0,22.0L75.0,2.0"')
      expect(svg).toContain('spark-area')
      expect(svg).toContain('aria-label="Wait"')
    })

    it('shows a single observation against a baseline and skips unavailable data', () => {
      const svg = renderToStaticMarkup(<Trendline label="Wait" values={[null, 1, NaN]} />)
      expect(svg).toContain('x1="50"')
      expect(svg).toContain('spark-base')
      expect(trendPoints([null, NaN])).toEqual([])
    })
  })

  describe('as bars', () => {
    it('draws one column per measured interval and leaves empty intervals blank', () => {
      const svg = renderToStaticMarkup(<Trendline kind="bars" label="Rate" values={[0, null, 100, 50]} />)
      expect(svg.match(/spark-bar/g)).toHaveLength(3)
      expect(svg).toContain('is-bars')
    })

    it('keeps a visible stub for a zero value', () => {
      const [zero, empty, full] = trendBars([0, null, 100])
      expect(zero?.h).toBeGreaterThan(0)
      expect(empty?.empty).toBe(true)
      expect(full?.h).toBeGreaterThan(zero?.h ?? 0)
    })

    it('renders nothing without any measured interval', () => {
      expect(renderToStaticMarkup(<Trendline kind="bars" label="Rate" values={[null, null]} />)).toBe('')
    })
  })
})

describe('smoothPath', () => {
  it('curves through three or more points without overshooting a flat run', () => {
    const d = smoothPath([
      { x: 0, y: 10 },
      { x: 10, y: 10 },
      { x: 20, y: 0 },
    ])
    expect(d.startsWith('M0.0,10.0C')).toBe(true)
    expect(d).toContain('10.0,10.0')
    const ys = [...d.matchAll(/-?\d+\.\d/g)].map((m) => Number(m[0])).filter((_, i) => i % 2 === 1)
    expect(Math.max(...ys)).toBeLessThanOrEqual(10)
    expect(Math.min(...ys)).toBeGreaterThanOrEqual(0)
  })
})
