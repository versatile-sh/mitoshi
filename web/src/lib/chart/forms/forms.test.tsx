import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { exact } from './exact'
import { HeatGrid } from './HeatGrid'
import { RankBars, RANK_MAX } from './RankBars'
import { TimeSeries } from './TimeSeries'
import type { Series } from './types'

vi.stubGlobal('location', { pathname: '/', search: '' })

const html = (node: ReactNode): string => renderToStaticMarkup(node)

const HOUR = 3_600_000
const axis = { from: 0, to: 3 * HOUR }
const one: Series = { key: 'p50', label: 'Median', color: 'red', values: [1, 2, 3] }
const two: Series = { ...one, key: 'p95', label: '<b>95th</b>' }

describe('exact', () => {
  it('writes a value in full for a tooltip and a table', () => {
    expect(exact('seconds', 0.42)).toBe('0.4s')
    expect([0.0004, 0.012, 0.0996].map((v) => exact('seconds', v))).toEqual(['0.4ms', '12ms', '100ms'])
    expect(exact('seconds', 95)).toBe('1m 35s')
    expect(exact('percent', 27.27)).toBe('27.3%')
    expect(exact('usd', 1.5)).toBe('$1.50')
    expect(exact('count', 12.345)).toBe('12.3')
  })
})

describe('TimeSeries', () => {
  it('says how to read it with the keyboard', () => {
    expect(
      html(
        <TimeSeries label="Run duration" axis={axis} size={HOUR} series={[one]} form="line" kind="seconds" />,
      ),
    ).toContain('aria-label="Run duration. Arrow keys read each interval."')
  })

  it('has no legend for one series', () => {
    expect(
      html(<TimeSeries label="A" axis={axis} size={HOUR} series={[one]} form="line" kind="seconds" />),
    ).not.toContain('ch-legend')
  })

  it('has a switch per series and for the band, with names escaped', () => {
    const out = html(
      <TimeSeries
        label="A"
        axis={axis}
        size={HOUR}
        series={[one, two]}
        form="line"
        kind="seconds"
        band={{ label: 'p10 to p95', low: [1], high: [2] }}
      />,
    )
    expect(out.match(/aria-pressed="true"/g)).toHaveLength(3)
    expect(out).toContain('&lt;b&gt;95th&lt;/b&gt;')
  })

  it('says the figure of a series over the whole range beside its name', () => {
    const out = html(
      <TimeSeries
        label="A"
        axis={axis}
        size={HOUR}
        series={[{ ...one, total: '32m' }, two]}
        form="line"
        kind="seconds"
      />,
    )
    expect(out).toContain('>32m</span>')
  })

  it('names lines at their ends in place of a legend, each with the value it ends with', () => {
    const before: Series = { ...one, key: 'p50/before', of: 'p50', label: 'Median before', before: true }
    const out = html(
      <TimeSeries
        label="A"
        axis={axis}
        size={HOUR}
        series={[{ ...one, values: [60, 95, null] }, two, before]}
        form="line"
        kind="seconds"
        named
      />,
    )
    expect(out).not.toContain('ch-legend')
    expect(out.match(/aria-pressed="true"/g)).toHaveLength(2)
    expect(out).toContain('>Median</span><span class="ch-key-total mono">1m 35s</span>')
    expect(out).not.toContain('Median before')
  })

  it('says that a bucket can be picked', () => {
    expect(
      html(
        <TimeSeries
          label="A"
          axis={axis}
          size={HOUR}
          series={[one]}
          form="bars"
          kind="count"
          onPick={() => undefined}
        />,
      ),
    ).toContain('Enter picks it')
  })
})

describe('HeatGrid', () => {
  it('names its rows and shows its scale', () => {
    const out = html(
      <HeatGrid label="Runs" rows={['Mon', 'Tue']} cols={['00:00']} values={[[1], [7]]} kind="count" />,
    )
    expect(out).toContain('<li>Mon</li>')
    expect(out).toContain('>7</span>')
  })

  it('counts what it does not draw', () => {
    const rows = Array.from({ length: 100 }, (_, i) => `row ${i}`)
    expect(html(<HeatGrid label="Runs" rows={rows} cols={['a']} values={[]} kind="count" />)).toContain(
      '40 more not drawn',
    )
  })
})

describe('RankBars', () => {
  const rows = [
    { id: 'a', label: 'e2e / shard <1>', value: 120, note: '3 runs', to: '/runs' },
    { id: 'b', label: 'lint', value: 30 },
  ]

  it('is a list with names, values and a stretched link per row that has one', () => {
    const out = html(<RankBars label="Slowest jobs" rows={rows} kind="seconds" />)
    expect(out).toContain('aria-label="Slowest jobs"')
    expect(out).toContain('e2e / shard &lt;1&gt;')
    expect(out).toContain('2m 00s')
    expect(out.match(/row-link/g)).toHaveLength(1)
  })

  it('keeps a long name on one line, whole in the page and never in a native title', () => {
    const long = 'npm_and_yarn in /docs/assets/src, /examples/cypress, /examples/jest - Update #1810799415'
    const out = html(<RankBars label="Slowest" rows={[{ id: 'a', label: long, value: 1 }]} kind="count" />)
    expect(out).toContain(`class="clip ch-rank-name">${long}</span>`)
    expect(out).not.toContain('title=')
  })

  it('draws each bar as its share of the largest', () => {
    expect(html(<RankBars label="Slowest jobs" rows={rows} kind="seconds" />)).toContain('--v:0.25')
  })

  it('has a tick box per row when it narrows the page, and a link still wins', () => {
    const out = html(
      <RankBars label="Slowest jobs" rows={rows} kind="seconds" picked={['b']} onPick={() => undefined} />,
    )
    expect(out).toContain('has-picks')
    expect(out).toMatch(
      /<button[^>]*type="button"[^>]*aria-pressed="true"[^>]*>.*<svg.*lint<\/span><\/button>/,
    )
    expect(out.match(/<button/g)).toHaveLength(1)
    expect(out.match(/ch-rank-tick/g)).toHaveLength(1)
  })

  it('keeps a bar for the smallest value and none for zero', () => {
    const uneven = [
      { id: 'a', label: 'e2e', value: 90_000 },
      { id: 'b', label: 'lint', value: 1 },
      { id: 'c', label: 'skip', value: 0 },
    ]
    const out = html(<RankBars label="Slowest jobs" rows={uneven} kind="seconds" />)
    expect(out.match(/--v:[\d.]+/g)).toEqual(['--v:1', '--v:0.01', '--v:0'])
  })

  it('says so when there is nothing to rank', () => {
    expect(html(<RankBars label="Slowest jobs" rows={[]} kind="seconds" />)).toContain('Nothing to rank')
  })

  it('stops at its limit and says how many are left', () => {
    const many = Array.from({ length: RANK_MAX + 7 }, (_, i) => ({ id: `${i}`, label: `job ${i}`, value: i }))
    expect(html(<RankBars label="Jobs" rows={many} kind="count" />)).toContain('7 more not drawn')
  })
})
