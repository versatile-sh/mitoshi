import { afterAll, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../../app/address.fixture'
import type { Finding } from '../../model/types'
import { findingMarkdown, insightMarkdown, insightsMarkdown } from './copy'
import { rankInsights } from './derive'
import type { FindingGroup, Insight } from './types'

const ctx = { repo: 'o/a', runs: 12 }

openBrowser('/insights?severity=high&range=7d')
afterAll(() => {
  vi.unstubAllGlobals()
})

const finding = (over: Partial<Finding>): Finding => ({
  id: 'f1',
  detector: 'PAR001',
  target: 'ubuntu-latest',
  title: 'One of 4 jobs runs longer than the others',
  severity: 'high',
  confidence: 'high',
  provisional: false,
  vs: '',
  evidence: {},
  savings: { seconds: null, usd: null },
  action: { kind: '', text: '' },
  ...over,
})

const insight = (g: Partial<FindingGroup>, occurrence: Finding | null): Insight => {
  const [i] = rankInsights([
    {
      detector: 'PAR001',
      target: 'ubuntu-latest',
      repo: 'o/a',
      workflow: 'ci',
      title: 'One of 4 jobs runs longer than the others',
      severity: 'high',
      confidence: 'high',
      count: 3,
      runs: 2,
      saving_s: 0,
      saving_usd: 0,
      per_week_s: null,
      per_week_usd: null,
      basis_days: 0,
      first_seen: '2026-12-17T10:00:00Z',
      last_seen: '2026-12-18T10:00:00Z',
      trend: 'steady',
      worst: { repo: 'o/a', run_id: 77, attempt: 1, saving_s: 0 },
      occurrence,
      ...g,
    },
  ])
  if (!i) throw new Error('no insight')
  return i
}

const clean = (text: string): void => {
  expect(text).not.toContain('undefined')
  expect(text).not.toContain('null')
  expect(text).not.toContain('NaN')
}

describe('insightMarkdown', () => {
  describe('with a failure insight pointing at a job and step', () => {
    const f = finding({
      detector: 'REL003',
      title: 'The job used 92% of its time',
      happened: 'It ran 55m 00s of 1h 00m.',
      severity: 'critical',
      job_id: 9,
      step: 4,
      evidence: { duration_s: { v: 3300, u: 's' }, timeout_s: { v: 3600, u: 's' } },
      action: { kind: 'config', text: 'Raise timeout-minutes or split the job.' },
    })
    const text = insightMarkdown(insight({ detector: 'REL003', severity: 'critical' }, f), ctx)

    it('names the repository, detector, severity and confidence', () => {
      expect(text).toContain('## REL003 (Close to the time limit): The job used 92% of its time')
      expect(text).toContain('- Repository: o/a')
      expect(text).toContain('- Severity: critical')
      expect(text).toContain('- Confidence: high')
    })

    it('links the worst run, job and step with absolute addresses', () => {
      expect(text).toContain('Worst run: #77 https://ci.example/run/o/a/77/1?range=7d\n')
      expect(text).toContain('Job: https://ci.example/run/o/a/77/1?job=9&range=7d\n')
      expect(text).toContain('Step 4: https://ci.example/run/o/a/77/1?job=9&step=4&range=7d\n')
    })

    it('carries the fix text and ends with the instruction', () => {
      expect(text).toContain('Raise timeout-minutes or split the job.')
      expect(
        text.endsWith("Apply the fix in this repository's workflows or code and explain the change."),
      ).toBe(true)
    })

    it('prints no undefined or null', () => {
      clean(text)
    })
  })

  describe('with a cost insight that has no fix and no estimate', () => {
    const f = finding({
      detector: 'CST001',
      title: 'The run cost $0.19 at the list price',
      happened: 'It adds up to 31 minutes.',
      severity: 'info',
    })
    const text = insightMarkdown(insight({ detector: 'CST001', severity: 'info' }, f), ctx)

    it('leaves out the fix and the savings lines', () => {
      expect(text).not.toContain('Fix:')
      expect(text).not.toContain('Estimated savings')
    })

    it('keeps the happened section and the instruction', () => {
      expect(text).toContain('What happened:\nIt adds up to 31 minutes.')
      expect(text).toContain('Apply the fix')
      clean(text)
    })
  })

  describe('with a shard insight that has savings', () => {
    const f = finding({
      evidence: { max_s: { v: 600, u: 's' }, mean_s: { v: 300, u: 's' }, jobs: { v: 4, u: '' } },
      savings: { seconds: 300, usd: 0.4, method: 'what the slowest job would lose' },
      action: { kind: 'rebalance_shards', text: 'Split the work by how long it takes.' },
    })
    const text = insightMarkdown(
      insight({ saving_s: 900, per_week_s: 3600, per_week_usd: 1.2, basis_days: 7 }, f),
      ctx,
    )

    it('states the weekly savings and the per-occurrence cost', () => {
      expect(text).toContain('Estimated savings: about 1h 00m per week')
      expect(text).toContain('Each occurrence costs about')
    })

    it('includes a fix block for the detector', () => {
      expect(text).toContain('```yaml')
      clean(text)
    })
  })

  describe('without an occurrence', () => {
    it('falls back to the group title and still prints no undefined', () => {
      const text = insightMarkdown(insight({}, null), ctx)
      expect(text).toContain('One of 4 jobs runs longer than the others')
      clean(text)
    })
  })
})

describe('findingMarkdown', () => {
  it('points at the run it was found in', () => {
    const text = findingMarkdown(finding({ job_id: 3 }), { repo: 'o/a', id: 5, attempt: 1 }, ctx)
    expect(text).toContain('Worst run: #5 https://ci.example/run/o/a/5/1?range=7d\n')
    clean(text)
  })
})

describe('insightsMarkdown', () => {
  const a = insight({ detector: 'REL003', severity: 'critical', per_week_s: 120 }, null)
  const b = insight({ detector: 'SET001', severity: 'low', saving_s: 90 }, null)
  const text = insightsMarkdown([a, b], ctx)

  it('opens with a header of repository, runs and total savings', () => {
    expect(text).toContain('# 2 insights to fix')
    expect(text).toContain('- Repository: o/a')
    expect(text).toContain('- Runs read: 12')
    expect(text).toContain('- Estimated savings: about')
  })

  it('joins the insights in the given order', () => {
    expect(text.indexOf('## REL003')).toBeLessThan(text.indexOf('## SET001'))
    expect(text.split('\n---\n')).toHaveLength(3)
  })

  it('prints no undefined or null for an empty list either', () => {
    clean(text)
    clean(insightsMarkdown([], {}))
  })
})
