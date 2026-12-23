import { describe, expect, it } from 'vite-plus/test'
import { runAt } from '../repos/runAt.fixture'
import { homeHealth } from './HealthByRepo'
import { fitRows } from './rowRoom'
import type { Health, RepoCardData } from './types'

const card = (repo: string, over: Partial<RepoCardData> = {}): RepoCardData => ({
  repo,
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

const ran = (day: number): Partial<RepoCardData> => ({ last_run: runAt(`2026-01-0${day}T00:00:00Z`) })

const red = (since: string): Partial<RepoCardData> => ({
  health: 'failing',
  reason: { rule: 'red', runs: 1, since },
})

const names = (repos: readonly RepoCardData[]): string[] => repos.map((r) => r.repo)

describe('homeHealth', () => {
  it('starts with what is failing, the one that is red for longest first, then what needs attention', () => {
    const out = homeHealth([
      card('o/ok', ran(9)),
      card('o/warn', { ...ran(2), health: 'warn' }),
      card('o/red', { ...ran(3), ...red('2026-01-03T00:00:00Z') }),
      card('o/redder', { ...ran(1), ...red('2026-01-01T00:00:00Z') }),
    ])
    expect(names(out)).toEqual(['o/redder', 'o/red', 'o/warn', 'o/ok'])
  })

  it('goes on with the one that ran last and ends with the ones that never ran', () => {
    const quiet = Array.from({ length: 4 }, (_, i) => card(`o/r${i}`, ran(i + 1)))
    const out = homeHealth([card('o/empty', { health: 'unknown' }), ...quiet])
    expect(names(out)).toEqual(['o/r3', 'o/r2', 'o/r1', 'o/r0', 'o/empty'])
  })
})

describe('the list of Home on a fleet of 1,000 repositories', () => {
  const fleet = Array.from({ length: 1000 }, (_, i) => {
    const health: Health = i % 40 === 0 ? 'failing' : 'ok'
    return card(`o/r${i}`, { ...ran(1), health })
  })

  it('shows the worst that fit and leaves the last line for how many are left', () => {
    const { rows, hidden } = fitRows(homeHealth(fleet), 12)
    expect(rows).toHaveLength(11)
    expect(rows.every((r) => r.health === 'failing')).toBe(true)
    expect(hidden).toBe(989)
  })

  it('needs no last line when every repository fits', () => {
    expect(fitRows(homeHealth(fleet.slice(0, 12)), 12)).toMatchObject({ hidden: 0 })
    expect(fitRows(homeHealth(fleet.slice(0, 12)), 12).rows).toHaveLength(12)
  })

  it('keeps one row in a panel too low for more', () => {
    expect(fitRows(homeHealth(fleet), 0).rows).toHaveLength(1)
  })
})
