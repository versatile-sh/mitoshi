import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { InsightItem } from './InsightItem'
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
    expect(html).toContain('Worst run id 1')
    expect(html).not.toContain('title="')
  })

  it('names the repository in a list of several, and says when the finding is new', () => {
    const html = renderToStaticMarkup(<InsightItem i={{ ...insight, isNew: true }} fleet />)
    expect(html).toContain('ins-repo')
    expect(html).toContain('>new<')
    expect(renderToStaticMarkup(<InsightItem i={{ ...insight, isNew: true }} />)).not.toContain('>new<')
  })

  it('mounts the details of a fleet row only once it is opened', () => {
    expect(renderToStaticMarkup(<InsightItem i={insight} fleet />)).not.toContain('Worst run')
    const open = renderToStaticMarkup(<InsightItem i={insight} fleet defaultOpen />)
    expect(open).toContain('href="#/r/o/a/insights"')
  })
})
