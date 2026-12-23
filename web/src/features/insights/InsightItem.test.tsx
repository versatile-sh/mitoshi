import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { finding } from '../run/testViews'
import { impactOf } from './impact'
import { InsightItem, numbersOf } from './InsightItem'
import { insightItem, insightPick } from './pickItem'
import type { Insight } from './types'

const insight: Insight = {
  key: 'PAR001/test-shard/o/a',
  detector: 'PAR001',
  target: 'test-shard',
  repo: 'o/a',
  workflows: ['ci'],
  title: 'One of 4 jobs runs 2.7 times as long as the others',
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
    expect(html).toContain('<dt>What it costs</dt>')
    expect(html).not.toContain('<dt>Fix</dt>')
  })

  it('says what happened in the words of the check, and nothing where they are missing', () => {
    const happened = 'It ran 13m 42s, the others 5m 05s on average.'
    const said = renderToStaticMarkup(
      <InsightItem i={{ ...insight, occurrence: finding({ happened }) }} defaultOpen />,
    )
    expect(said).toContain(`<dt>Happened</dt><dd>${happened}</dd>`)
    const old = renderToStaticMarkup(<InsightItem i={{ ...insight, occurrence: finding({}) }} defaultOpen />)
    expect(old).not.toContain('<dt>Happened</dt>')
  })

  it('names the repository in a list of several and leaves it out in a list of one', () => {
    expect(renderToStaticMarkup(<InsightItem i={insight} />)).toContain('ins-repo')
    expect(renderToStaticMarkup(<InsightItem i={insight} one />)).not.toContain('ins-repo')
  })

  it('says when the finding is new', () => {
    expect(renderToStaticMarkup(<InsightItem i={{ ...insight, isNew: true }} />)).toContain('>new<')
    expect(renderToStaticMarkup(<InsightItem i={insight} />)).not.toContain('>new<')
  })

  it('mounts its details only once it is opened and never uses a native title', () => {
    const row = renderToStaticMarkup(<InsightItem i={insight} />)
    expect(row).not.toContain('worst run')
    expect(row).not.toContain('title="')
    const open = renderToStaticMarkup(<InsightItem i={insight} defaultOpen />)
    expect(open).toContain('2 times in 2 runs of ci')
  })

  it('leaves the page by one link only, which says so', () => {
    const open = renderToStaticMarkup(<InsightItem i={insight} defaultOpen />)
    expect(open.match(/href=/g)).toHaveLength(1)
    expect(open).toMatch(/<a [^>]*href=[^>]*>Open the worst run<\/a>/)
  })

  it('keeps the code of the detector out of the row', () => {
    const row = renderToStaticMarkup(<InsightItem i={insight} />)
    expect(row).not.toContain('PAR001')
    expect(row).toContain('<b class="mono">10m 00s</b> <span class="muted">a week</span>')
  })
})

describe('insightItem', () => {
  it('says what to fix, what found it, how bad it is and what it costs', () => {
    const item = insightItem({ ...insight, isNew: true })
    expect(item.title).toBe('One of 4 jobs runs 2.7 times as long as the others')
    expect(item.note).toBe('Uneven split')
    expect(renderToStaticMarkup(<>{item.mark}</>)).toContain('>new<')
    expect(renderToStaticMarkup(<>{item.figures}</>)).toBe('<span><b>10m 00s</b> a week</span>')
  })

  it('has the job of a step that took longer on the line below', () => {
    const occurrence = finding({
      detector: 'REG001',
      title: 'Took 47s, usually 2s',
      evidence: { current_s: { v: 47, u: 's' }, median_s: { v: 2, u: 's' } },
      untrusted: { job: 'build', step: 'Run ./.github/actions/tools' },
    })
    const item = insightItem({ ...insight, detector: 'REG001', title: occurrence.title, occurrence })
    expect(item.title).toBe('Run ./.github/actions/tools took 47s, usually 2s')
    expect(item.note).toBe('build · Slower than usual')
  })

  it('has a short key for the address, one for each target', () => {
    expect(insightPick(insight)).toMatch(/^[a-z0-9]{1,7}$/)
    expect(insightPick(insight)).not.toBe(insightPick({ ...insight, key: 'PAR001/test-shard/o/b' }))
  })
})

describe('numbersOf', () => {
  it('puts two numbers of one name into one fact', () => {
    const names = numbersOf({
      id: 'HIST001/1',
      detector: 'HIST001',
      target: 'browser (3/4)',
      severity: 'low',
      confidence: 'high',
      provisional: false,
      title: '22% slower',
      vs: '',
      evidence: {
        duration_s: { v: 913, u: 's' },
        delta_pct: { v: 21.9, u: 'pct' },
        delta_s: { v: 164, u: 's' },
      },
      savings: { seconds: null, usd: null },
      action: { kind: '', text: '' },
    }).map(([name]) => name)
    expect(names).toEqual([...new Set(names)])
    expect(names).toContain('Change')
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
