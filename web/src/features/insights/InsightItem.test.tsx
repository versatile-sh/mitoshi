import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { impactOf, InsightItem } from './InsightItem'
import type { Insight } from './types'

const insight: Insight = {
  key: 'PAR001/test-shard/o/a',
  detector: 'PAR001',
  target: 'test-shard',
  repo: 'o/a',
  workflows: ['ci'],
  title: 'Shard imbalance',
  severity: 'high',
  confidence: 'high',
  count: 2,
  runs: 2,
  savingS: 100,
  savingUsd: 0,
  perWeekS: 600,
  perWeekUsd: null,
  basisDays: 7,
  firstSeen: '2026-12-17T10:00:00Z',
  lastSeen: '2026-12-18T10:00:00Z',
  trend: 'steady',
  isNew: false,
  worst: { repo: 'o/a', run_id: 1, attempt: 1, saving_s: 60 },
  occurrence: null,
  impactS: 600,
}

describe('InsightItem', () => {
  it('is one line with a toggle until it is opened', () => {
    const html = renderToStaticMarkup(<InsightItem i={insight} />)
    expect(html).toContain('aria-expanded="false"')
    expect(html).toContain('class="ins-name clip"')
    expect(html).toContain('data-open="false"')
  })

  it('opens when it is the first of the list', () => {
    const html = renderToStaticMarkup(<InsightItem i={insight} defaultOpen />)
    expect(html).toContain('aria-expanded="true"')
    expect(html).toContain('data-open="true"')
  })

  it('leaves out the Fix row when the finding carries no action and no fix', () => {
    const html = renderToStaticMarkup(<InsightItem i={insight} defaultOpen />)
    expect(html).toContain('<dt>Why it matters</dt>')
    expect(html).not.toContain('<dt>Fix</dt>')
  })

  it('keeps the evidence mounted but inert while closed and never uses a native title', () => {
    const html = renderToStaticMarkup(<InsightItem i={insight} />)
    expect(html).toContain('Open the worst run')
    expect(html).not.toContain('title="')
  })

  it('names the repository in a list of several, and says when the finding is new', () => {
    const html = renderToStaticMarkup(<InsightItem i={{ ...insight, isNew: true }} fleet />)
    expect(html).toContain('ins-repo')
    expect(html).toContain('>new<')
    expect(renderToStaticMarkup(<InsightItem i={{ ...insight, isNew: true }} />)).not.toContain('>new<')
  })

  it('mounts the details of a fleet row only once it is opened', () => {
    expect(renderToStaticMarkup(<InsightItem i={insight} fleet />)).not.toContain('worst run')
    const open = renderToStaticMarkup(<InsightItem i={insight} fleet defaultOpen />)
    expect(open).toContain('2 times in 2 runs of ci')
  })

  it('leaves the page by one link only, which says so', () => {
    const open = renderToStaticMarkup(<InsightItem i={insight} fleet defaultOpen />)
    expect(open.match(/href=/g)).toHaveLength(1)
    expect(open).toMatch(/<a [^>]*href=[^>]*>Open the worst run<\/a>/)
  })

  it('keeps the code of the detector out of the row', () => {
    const row = renderToStaticMarkup(<InsightItem i={insight} fleet />)
    expect(row).not.toContain('PAR001')
    expect(row).toContain('<b class="mono">10m 00s</b> <span class="muted">a week</span>')
  })
})

describe('impactOf', () => {
  it('says over what it was measured, in the singular for one day', () => {
    expect(impactOf(insight).basis).toBe('That is 10m 00s a week at the rate of the last 7 days.')
    expect(impactOf({ ...insight, basisDays: 1 }).basis).toContain('at the rate of the last day.')
    expect(impactOf({ ...insight, perWeekS: null, runs: 1 })).toMatchObject({
      value: '1m 40s',
      unit: 'in 1 run',
    })
    expect(impactOf({ ...insight, perWeekS: null, savingS: 0 }).unit).toBe('No estimate')
  })
})
