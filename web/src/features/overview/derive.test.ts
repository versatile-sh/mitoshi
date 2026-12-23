import { describe, expect, it } from 'vite-plus/test'
import { filterRepos, healthCounts, someOf, sparkTone, totals } from './derive'
import { noPanels, readPanels } from './panelConfig'
import { runAt } from '../repos/runAt.fixture'
import type { Health, RepoCardData } from './types'

const card = (repo: string, health: Health, extra: Partial<RepoCardData> = {}): RepoCardData => ({
  repo,
  provider: 'github',
  default_branch: 'main',
  health,
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
  ...extra,
})

const repos = [card('o/ok', 'ok'), card('o/bad', 'failing'), card('o/meh', 'warn'), card('o/new', 'unknown')]

describe('someOf', () => {
  it('names up to three repositories', () => {
    expect(someOf(['vtc'])).toBe('vtc')
    expect(someOf(['vtc', 'vxc', 'mitoshi'])).toBe('vtc, vxc, and mitoshi')
  })

  it('names two of many and counts the rest, so that the line stays one line', () => {
    const fleet = Array.from({ length: 1000 }, (_, i) => `service-${i}`)
    expect(someOf(fleet)).toBe('service-0, service-1, and 998 more')
  })
})

describe('filterRepos', () => {
  it('sorts by the most recent run, never-run last', () => {
    const dated = [
      card('o/old', 'ok', { last_run: runAt('2026-01-01T00:00:00Z') }),
      card('o/none', 'failing'),
      card('o/new', 'ok', { last_run: runAt('2026-01-02T00:00:00Z') }),
    ]
    expect(filterRepos(dated, 'all', '').map((r) => r.repo)).toEqual(['o/new', 'o/old', 'o/none'])
  })
  it('filters by health and search', () => {
    expect(filterRepos(repos, 'failing', '').map((r) => r.repo)).toEqual(['o/bad'])
    expect(filterRepos(repos, 'all', ' ME').map((r) => r.repo)).toEqual(['o/meh'])
  })
})

describe('healthCounts', () => {
  it('counts each health', () => {
    expect(healthCounts(repos)).toEqual({ all: 4, failing: 1, warn: 1, ok: 1 })
  })
})

describe('totals', () => {
  it('sums the counters and takes the success rate over all runs, not over the repositories', () => {
    const t = totals([
      card('a/a', 'ok', {
        running: 1,
        failed_24h: 2,
        success_rate_7d: 90,
        settled_7d: 100,
        p50_duration_s: 100,
      }),
      card('b/b', 'ok', {
        running: 2,
        queued: 3,
        open_prs: 4,
        success_rate_7d: 0,
        settled_7d: 20,
        p50_duration_s: 300,
      }),
      card('c/c', 'unknown'),
    ])
    expect(t).toEqual({
      running: 3,
      queued: 3,
      failed_24h: 2,
      open_prs: 4,
      week: { passed: 90, failed: 30, of: 120, passedPct: 75, failedPct: 25 },
      p50_duration_s: 100,
    })
  })
})

describe('sparkTone', () => {
  it('maps conclusions to tones', () => {
    expect(sparkTone('success')).toBe('ok')
    expect(sparkTone('timed_out')).toBe('danger')
    expect(sparkTone('')).toBe('accent')
  })
})

describe('readPanels', () => {
  it('uses defaults without a dashboard', () => {
    expect(readPanels({ mode: 'server' })).toBe(noPanels)
    expect(readPanels(null)).toBe(noPanels)
  })
  it('reads valid panels and clamps spans; a type that is no word is none', () => {
    const panels = readPanels({
      dashboard: {
        panels: [
          { id: 'a', type: 'repos', span: 99 },
          { type: 'stat', repo: 'o/r', span: 3, metric: 'p50_duration' },
          { id: 'costs', type: 'acme:costs', span: 6, height: 200 },
          { id: 'x', type: 7, span: 3 },
          {
            span: 4,
            stack: [
              { id: 'b', type: 'cost' },
              { id: 'y', type: '' },
            ],
          },
          { span: 4, stack: [] },
        ],
      },
    })
    expect(panels).toEqual([
      { id: 'a', type: 'repos', span: 12 },
      { id: 'stat-1', type: 'stat', repo: 'o/r', span: 3, metric: 'p50_duration' },
      { id: 'costs', type: 'acme:costs', span: 6, height: 100 },
      { span: 4, stack: [{ id: 'b', type: 'cost', span: 12 }] },
    ])
  })
})
