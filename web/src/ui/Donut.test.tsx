import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Donut, DonutSkeleton, sweepOrigin } from './Donut'
import { ShareStack } from './ShareStack'

const html = (node: React.ReactNode): string => renderToStaticMarkup(node)

const data = [
  { key: 'ok', label: 'Passed', value: 8, tone: 'ok' as const },
  { key: 'bad', label: 'Failed', value: 2, tone: 'danger' as const, to: '#/runs' },
]

describe('sweepOrigin', () => {
  const ring = [
    { key: 'ok', start: 0, end: 80 },
    { key: 'bad', start: 80, end: 100 },
  ]

  it('opens a first ring from the top', () => {
    expect(sweepOrigin(null, ring)).toEqual([
      { key: 'ok', start: 0, end: 0 },
      { key: 'bad', start: 0, end: 0 },
    ])
  })

  it('moves an arc from the one of the same name and opens a new one where it stands', () => {
    const next = [
      { key: 'bad', start: 0, end: 50 },
      { key: 'off', start: 50, end: 100 },
    ]
    expect(sweepOrigin(ring, next)).toEqual([
      { key: 'bad', start: 80, end: 100 },
      { key: 'off', start: 50, end: 50 },
    ])
  })

  it('draws at once when nothing changed or the ring is one whole circle', () => {
    expect(sweepOrigin(ring, [...ring])).toBeNull()
    expect(sweepOrigin(ring, [{ key: 'ok', start: 0, end: 100 }])).toBeNull()
  })
})

describe('Donut', () => {
  it('summarises the chart in the image label', () => {
    const out = html(<Donut data={data} label="Run outcomes" unit="runs" />)
    expect(out).toContain('role="img"')
    expect(out).toContain('aria-label="Run outcomes: Passed 8 runs (80%), Failed 2 runs (20%)"')
  })

  it('carries a hidden table of every segment', () => {
    const out = html(<Donut data={data} label="Run outcomes" />)
    expect(out).toContain('class="visually-hidden"')
    expect(out).toContain('<th scope="row">Passed</th>')
    expect(out).toContain('<td>20%</td>')
  })

  it('links a segment that has a target and shows the rest as focusable rows', () => {
    const out = html(<Donut data={data} label="Run outcomes" />)
    expect(out).toContain('href="#/runs"')
    expect(out).toContain('tabindex="0"')
  })

  it('shows the empty state for a zero total', () => {
    const out = html(<Donut data={[{ key: 'a', label: 'A', value: 0 }]} label="Runs" emptyLabel="No runs" />)
    expect(out).toContain('No runs')
    expect(out).toContain('data-empty')
    expect(out).toContain('Runs: no data')
    expect(out).not.toContain('donut-legend')
  })

  it('draws one full circle for a single segment', () => {
    const out = html(<Donut data={[{ key: 'a', label: 'A', value: 3 }]} label="Runs" />)
    expect(out).toContain('<circle class="donut-arc')
  })

  it('folds a long tail into Other', () => {
    const many = Array.from({ length: 9 }, (_, i) => ({ key: `k${i}`, label: `K${i}`, value: i + 1 }))
    expect(html(<Donut data={many} label="Kinds" />)).toContain('Other')
  })

  it('reserves its box while loading', () => {
    const out = html(<DonutSkeleton />)
    expect(out).toContain('aria-busy="true"')
    expect(out).toContain('donut-ring')
  })
})

describe('ShareStack', () => {
  it('labels the bar with the same summary and lists the legend', () => {
    const out = html(<ShareStack data={data} label="Outcomes" />)
    expect(out).toContain('aria-label="Outcomes: Passed 8 (80%), Failed 2 (20%)"')
    expect(out).toContain('Failed')
  })

  it('renders an empty bar without a legend for no data', () => {
    const out = html(<ShareStack data={[]} label="Outcomes" />)
    expect(out).toContain('Outcomes: no data')
    expect(out).not.toContain('sharestack-legend')
  })
})
