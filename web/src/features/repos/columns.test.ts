import { describe, expect, it } from 'vite-plus/test'
import type { RepoCardData } from '../overview/types'
import { repoColumns } from './columns'
import { runAt } from './runAt.fixture'

const card = (over: Partial<RepoCardData> = {}): RepoCardData => ({
  repo: 'acme/shop',
  provider: 'github',
  default_branch: 'main',
  health: 'ok',
  running: 0,
  queued: 0,
  failed_24h: 0,
  success_rate_7d: null,
  p50_duration_s: null,
  p50_trend_pct: null,
  open_prs: 0,
  sparkline: [],
  ...over,
})

const rem = (cards: RepoCardData[], column: string, org = 'acme'): number =>
  Number.parseFloat(String(Object.entries(repoColumns(cards, org)).find(([name]) => name === column)?.[1]))

const red = (since: string): RepoCardData =>
  card({
    health: 'failing',
    reason: { rule: 'red', branch: 'main', workflow: 'release-and-publish', runs: 4, since },
  })

describe('repoColumns', () => {
  it('asks for a narrow first column when every name is short', () => {
    expect(rem([card()], '--rl-names')).toBeLessThan(8)
    expect(rem([card(), card({ repo: 'acme/design-system-product-089' })], '--rl-names')).toBeGreaterThan(13)
  })

  it('counts the owner of a repository outside the organization of the page', () => {
    expect(rem([card({ repo: 'elsewhere/shop' })], '--rl-names')).toBeGreaterThan(
      rem([card()], '--rl-names') + 2,
    )
  })

  it('asks for the whole title of the last run', () => {
    const run = runAt('2026-12-18T10:00:00Z')
    const long = { ...run, title: 'Merge pull request #695 from versatile-sh/fix/693-config-typescript' }
    expect(rem([card({ last_run: long })], '--rl-titles')).toBeGreaterThan(
      rem([card({ last_run: run })], '--rl-titles'),
    )
    expect(rem([card({ last_run: long })], '--rl-titles')).toBeGreaterThan((425 + 24) / 16)
  })

  it('tells the reason with and without what only a wide list has room for', () => {
    const cards = [red('2026-12-18T10:00:00Z')]
    expect(rem(cards, '--rl-reasons')).toBeGreaterThan(rem(cards, '--rl-short-reasons'))
  })

  it('asks for the same room at any time of the day, so that a minute moves no column', () => {
    expect(repoColumns([red('2026-12-18T10:00:00Z')], 'acme')).toEqual(
      repoColumns([red('2026-11-02T03:17:00Z')], 'acme'),
    )
  })
})
