import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { smoothPath } from '../lib/chart/chartKit'
import { Trendline, trendBars, trendPoints } from './Trendline'

describe('trendPoints', () => {
  it('keeps gaps on the time axis and scales valid samples into the plot', () => {
    expect(trendPoints([4, null, 10])).toEqual([{ x: 0, y: 22 }, null, { x: 100, y: 2 }])
    expect(trendPoints([0, 0]).map((p) => p?.y)).toEqual([12, 12])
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
