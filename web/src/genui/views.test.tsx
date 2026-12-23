import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import type { FindingGroup } from '../features/insights/types'
import type { Finding } from '../model/types'
import { CompareView, FindingView, InsightView, PrChecksView, TrendSeriesView } from './views'

vi.stubGlobal('location', { pathname: '/', search: '' })

const html = (node: ReactNode): string => renderToStaticMarkup(node)

const words = (node: ReactNode): string => html(node).replace(/<[^>]*>/g, '')

const group = (over: Partial<FindingGroup> = {}): FindingGroup => ({
  detector: 'PAR001',
  target: 'e2e',
  repo: 'o/r',
  workflow: 'ci',
  title: 'One shard is slow <img src=x>',
  severity: 'high',
  confidence: 'high',
  count: 3,
  runs: 3,
  saving_s: 90,
  saving_usd: 0,
  per_week_s: 600,
  per_week_usd: null,
  basis_days: 7,
  first_seen: '2026-12-10T10:00:00Z',
  last_seen: '2026-12-18T10:00:00Z',
  trend: 'steady',
  worst: { repo: 'o/r', run_id: 7, attempt: 1, saving_s: 60 },
  occurrence: null,
  ...over,
})

const run = (id: number) => ({ repo: 'o/r', id, attempt: 1 })

const many = Array.from({ length: 11 }, (_, i) => group({ target: `job ${i}` }))

describe('InsightView', () => {
  it('is a short list and not the table of the whole page, with a way to each insight and to all', () => {
    const out = html(<InsightView data={{ groups: many, analysed: 40 }} />)
    expect(out).not.toContain('<table')
    expect(out.match(/<li/g)).toHaveLength(8)
    expect(out).toContain('One shard is slow &lt;img src=x&gt;')
    expect(out).toMatch(/href="[^"]*\/o\/r[^"]*open=/)
    expect(out).toContain('The 8 that cost most of 11, from 40 analysed runs.')
    expect(out).toContain('All insights of o/r')
  })

  it('says what a fix saves, and the repository only when there is more than one', () => {
    expect(words(<InsightView data={{ groups: [group()] }} />)).toContain('Could save 10m 00s a week')
    const two = words(<InsightView data={{ groups: [group(), group({ repo: 'o/web' })] }} />)
    expect(two).toContain('o/web could save 10m 00s a week')
    expect(two).toContain('All insights')
  })

  it('says so when there is none', () => {
    expect(html(<InsightView data={{ groups: [] }} />)).toContain('No insights')
  })
})

const finding = (text: string): Finding => ({
  id: text || 'none',
  detector: 'CST001',
  target: 'run',
  title: 'This run costs $3.39',
  severity: 'info',
  confidence: 'high',
  provisional: false,
  vs: '',
  evidence: {},
  savings: { seconds: null, usd: null },
  action: { kind: 'none', text },
})

describe('FindingView', () => {
  it('gives the advice its line, and draws no empty one when there is no advice', () => {
    expect(words(<FindingView data={{ findings: [finding('Use fewer runners.')] }} />)).toContain(
      'Use fewer runners.',
    )
    expect(html(<FindingView data={{ findings: [finding('')] }} />)).not.toContain('class="note')
  })
})

describe('TrendSeriesView', () => {
  it('writes the figures of the line beside it, seconds as durations', () => {
    const out = words(<TrendSeriesView data={{ label: 'o/r run duration (s)', values: [60, 120, 90] }} />)
    expect(out).toContain('o/r run duration')
    expect(out).not.toContain('(s)')
    expect(out).toContain('First1m 00s')
    expect(out).toContain('Last1m 30s')
    expect(out).toContain('Highest2m 00s')
  })

  it('keeps a number that is no time, and says when there is nothing to draw', () => {
    expect(words(<TrendSeriesView data={{ label: 'Runs a day', values: [3, 1200.5] }} />)).toContain(
      'Last1,200.5',
    )
    expect(words(<TrendSeriesView data={{ label: 'Runs a day', values: [] }} />)).toBe('Nothing to draw yet')
  })
})

describe('CompareView', () => {
  const data = {
    a: { run: run(7), wall_s: 100 },
    b: { run: run(8), wall_s: 130 },
    jobs: [{ job: 'build', a_s: 60, b_s: 90, delta_s: 30, delta_pct: 50 }],
    steps: [],
  }

  it('says in one sentence how long each run took', () => {
    expect(words(<CompareView data={data} />)).toContain('Run id 7 took 1m 40s, run id 8 took 2m 10s')
  })
})

describe('PrChecksView', () => {
  const pr = { repo: 'o/r', number: 9, state: 'open', draft: false }

  it('leads with the title, and with the number when there is no title', () => {
    const data = { pr, checks: [], checks_total: 0, truncated: false }
    expect(words(<PrChecksView data={{ ...data, title: 'Pin the stub' }} />)).toContain(
      'Pin the stubopen#9 of o/r',
    )
    expect(words(<PrChecksView data={data} />)).toContain('Pull request #9openo/r')
  })
})
