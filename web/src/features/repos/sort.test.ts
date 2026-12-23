import { describe, expect, it } from 'vite-plus/test'
import type { RepoCardData } from '../overview/types'
import type { RepoHistory } from './history'
import { runAt } from './runAt.fixture'
import { DEFAULT_REPO_SORT, parseRepoSort, sortParam, sortRepos, toggleRepoSort } from './sort'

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

const ran = (finished: number, failed: number): RepoHistory => ({
  finished: [finished],
  failed: [failed],
  p50_s: [60],
  main: { workflow: 'ci', runs: finished, p50_s: 60 },
})

const history = (main: { p50_s: number; before_s?: number; after_s?: number }): RepoHistory => ({
  finished: [2],
  failed: [0],
  p50_s: [main.p50_s],
  main: { workflow: 'ci', runs: 2, ...main },
})

const names = (rs: RepoCardData[]) => rs.map((r) => r.repo)

const repos = [
  card('o/Beta', { last_run: runAt('2026-01-02T00:00:00Z'), open_prs: 3, history: ran(9, 4), runs: 9 }),
  card('o/alpha', { last_run: runAt('2026-01-03T00:00:00Z'), open_prs: 1, history: ran(2, 0), runs: 20 }),
  card('o/zed'),
  card('o/Gamma', { last_run: runAt('2026-01-01T00:00:00Z'), open_prs: 7, p50_duration_s: 30, runs: 5 }),
]

describe('sortRepos', () => {
  it('defaults to the newest run first with repositories that never ran last', () => {
    expect(names(sortRepos(repos, DEFAULT_REPO_SORT))).toEqual(['o/alpha', 'o/Beta', 'o/Gamma', 'o/zed'])
  })

  it('keeps repositories without a run last when the last run is ascending', () => {
    expect(names(sortRepos(repos, { key: 'last', dir: 'asc' }))).toEqual([
      'o/Gamma',
      'o/Beta',
      'o/alpha',
      'o/zed',
    ])
  })

  it('sorts the name case-insensitively both ways', () => {
    expect(names(sortRepos(repos, { key: 'repo', dir: 'asc' }))).toEqual([
      'o/alpha',
      'o/Beta',
      'o/Gamma',
      'o/zed',
    ])
    expect(names(sortRepos(repos, { key: 'repo', dir: 'desc' }))).toEqual([
      'o/zed',
      'o/Gamma',
      'o/Beta',
      'o/alpha',
    ])
  })

  it('sorts numeric columns with empty values last', () => {
    expect(names(sortRepos(repos, { key: 'success', dir: 'desc' }))).toEqual([
      'o/alpha',
      'o/Beta',
      'o/Gamma',
      'o/zed',
    ])
    expect(names(sortRepos(repos, { key: 'runs', dir: 'desc' }))[0]).toBe('o/Beta')
  })

  it('sorts by the duration of the main workflow and by how it changed', () => {
    const timed = [
      card('o/quick', { history: history({ p50_s: 60, before_s: 60, after_s: 60 }) }),
      card('o/slower', { history: history({ p50_s: 90, before_s: 60, after_s: 120 }) }),
      card('o/new', { history: history({ p50_s: 300 }) }),
      card('o/none'),
    ]
    expect(names(sortRepos(timed, { key: 'duration', dir: 'desc' }))).toEqual([
      'o/new',
      'o/slower',
      'o/quick',
      'o/none',
    ])
    expect(names(sortRepos(timed, { key: 'trend', dir: 'desc' }))).toEqual([
      'o/slower',
      'o/quick',
      'o/new',
      'o/none',
    ])
  })

  it('leads with the repository red for longest, then the one with most failures', () => {
    const states = [
      card('o/green'),
      card('o/unknown', { health: 'unknown' }),
      card('o/warn-few', { health: 'warn', reason: { rule: 'success_rate', runs: 1, of: 4 } }),
      card('o/warn-many', { health: 'warn', reason: { rule: 'success_rate', runs: 6, of: 9 } }),
      card('o/red-new', {
        health: 'failing',
        reason: { rule: 'red', runs: 1, since: '2026-01-05T00:00:00Z' },
      }),
      card('o/red-old', {
        health: 'failing',
        reason: { rule: 'red', runs: 1, since: '2026-01-01T00:00:00Z' },
      }),
    ]
    expect(names(sortRepos(states, { key: 'health', dir: 'desc' }))).toEqual([
      'o/red-old',
      'o/red-new',
      'o/warn-many',
      'o/warn-few',
      'o/unknown',
      'o/green',
    ])
  })
})

describe('toggleRepoSort', () => {
  it('flips the active column and starts another at its natural direction', () => {
    expect(toggleRepoSort(DEFAULT_REPO_SORT, 'last')).toEqual({ key: 'last', dir: 'asc' })
    expect(toggleRepoSort(DEFAULT_REPO_SORT, 'repo')).toEqual({ key: 'repo', dir: 'asc' })
    expect(toggleRepoSort(DEFAULT_REPO_SORT, 'duration')).toEqual({ key: 'duration', dir: 'desc' })
  })
})

describe('the order in the address', () => {
  const byHealth = { key: 'health', dir: 'desc' } as const

  it('names the column alone while its direction is the natural one', () => {
    expect(sortParam({ key: 'runs', dir: 'desc' })).toBe('runs')
    expect(sortParam({ key: 'runs', dir: 'asc' })).toBe('runs.asc')
    expect(sortParam({ key: 'repo', dir: 'asc' })).toBe('repo')
  })

  it('reads back what it wrote', () => {
    for (const sort of [
      { key: 'trend', dir: 'asc' },
      { key: 'repo', dir: 'desc' },
      { key: 'success', dir: 'desc' },
    ] as const)
      expect(parseRepoSort(sortParam(sort), byHealth)).toEqual(sort)
  })

  it('falls back when the address names no column of the table', () => {
    for (const text of [null, '', 'nope', '__proto__.asc'])
      expect(parseRepoSort(text, byHealth)).toEqual(byHealth)
    expect(parseRepoSort('runs.sideways', byHealth)).toEqual({ key: 'runs', dir: 'desc' })
  })
})
