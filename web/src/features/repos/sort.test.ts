import { describe, expect, it } from 'vite-plus/test'
import type { RepoCardData } from '../overview/types'
import { runAt } from './runAt.fixture'
import { DEFAULT_REPO_SORT, sortRepos, toggleRepoSort } from './sort'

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

const names = (rs: RepoCardData[]) => rs.map((r) => r.repo)

const repos = [
  card('o/Beta', { last_run: runAt('2026-01-02T00:00:00Z'), open_prs: 3, success_rate_7d: 0.5, runs: 9 }),
  card('o/alpha', { last_run: runAt('2026-01-03T00:00:00Z'), open_prs: 1, success_rate_7d: 0.9, runs: 2 }),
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
    expect(names(sortRepos(repos, { key: 'prs', dir: 'desc' }))).toEqual([
      'o/Gamma',
      'o/Beta',
      'o/alpha',
      'o/zed',
    ])
    expect(names(sortRepos(repos, { key: 'success', dir: 'desc' }))).toEqual([
      'o/alpha',
      'o/Beta',
      'o/Gamma',
      'o/zed',
    ])
    expect(names(sortRepos(repos, { key: 'runs', dir: 'desc' }))[0]).toBe('o/Beta')
    expect(names(sortRepos(repos, { key: 'p50', dir: 'asc' }))[0]).toBe('o/Gamma')
  })
})

describe('toggleRepoSort', () => {
  it('flips the active column and starts another at its natural direction', () => {
    expect(toggleRepoSort(DEFAULT_REPO_SORT, 'last')).toEqual({ key: 'last', dir: 'asc' })
    expect(toggleRepoSort(DEFAULT_REPO_SORT, 'repo')).toEqual({ key: 'repo', dir: 'asc' })
    expect(toggleRepoSort(DEFAULT_REPO_SORT, 'prs')).toEqual({ key: 'prs', dir: 'desc' })
  })
})
