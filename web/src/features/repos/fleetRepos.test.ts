import { describe, expect, it } from 'vite-plus/test'
import type { RepoCardData } from '../overview/types'
import {
  changeText,
  countedRuns,
  isRepoFiltered,
  judgedOn,
  listedRepos,
  noRepoFilter,
  passedShare,
  readRepoFilter,
  reasonText,
  reposCsv,
  someNames,
  WORST_FIRST,
  writeRepoFilter,
  type RepoFilter,
} from './fleetRepos'
import { runAt } from './runAt.fixture'

const NOW = Date.parse('2026-12-18T12:00:00Z')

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

const slower = {
  finished: [3, 4],
  failed: [1, 0],
  p50_s: [500, 590],
  main: { workflow: 'ci', runs: 7, p50_s: 550, before_s: 508, after_s: 591 },
}

const all: RepoFilter = { ...noRepoFilter, sort: WORST_FIRST }

describe('the filters in the address', () => {
  it('read back what they wrote, in one order whatever was picked first', () => {
    const q = new URLSearchParams()
    const picked: RepoFilter = {
      health: ['failing', 'warn'],
      slower: true,
      search: 'shop & co',
      sort: { key: 'duration', dir: 'asc' },
    }
    writeRepoFilter(q, { ...picked, health: ['warn', 'failing'] })
    expect(q.get('health')).toBe('failing,warn')
    expect(readRepoFilter(new URLSearchParams(q.toString()))).toEqual(picked)
  })

  it('leave no trace once they are cleared', () => {
    const q = new URLSearchParams('health=warn&slower=1&q=x&sort=runs&other=1')
    writeRepoFilter(q, { ...noRepoFilter, sort: WORST_FIRST })
    expect(q.toString()).toBe('other=1')
  })

  it('ignore what the page does not know', () => {
    expect(readRepoFilter(new URLSearchParams('health=great,,warn&slower=yes&sort=constructor'))).toEqual({
      ...all,
      health: ['warn'],
    })
  })
})

describe('listedRepos', () => {
  const cards = [
    card('acme/web-shop', { health: 'failing' }),
    card('acme/orders', { health: 'warn', history: slower }),
    card('acme/docs'),
  ]
  const names = (f: Partial<RepoFilter>): string[] =>
    listedRepos(cards, { ...all, ...f }).map((c) => c.repo.replace('acme/', ''))

  it('lists every repository with the worst first', () => {
    expect(names({})).toEqual(['web-shop', 'orders', 'docs'])
    expect(isRepoFiltered(all)).toBe(false)
  })

  it('narrows by health, by slowdown and by name', () => {
    expect(names({ health: ['failing', 'warn'] })).toEqual(['web-shop', 'orders'])
    expect(names({ slower: true })).toEqual(['orders'])
    expect(names({ search: ' SHOP ' })).toEqual(['web-shop'])
    expect(names({ health: ['ok'], slower: true })).toEqual(['orders', 'docs'])
    expect(isRepoFiltered({ ...all, search: ' ' })).toBe(false)
    expect(isRepoFiltered({ ...all, health: ['ok'] })).toBe(true)
  })
})

const said = (over: Partial<RepoCardData>): string => reasonText(card('acme/web', over), NOW)

const passing = (runs: number, of: number, branch = 'main'): string =>
  said({ health: 'ok', reason: { rule: 'passing', runs, of, branch } })

const ran = (finished: number, failed: number, over: Partial<RepoCardData> = {}): RepoCardData =>
  card('acme/web', {
    runs: finished,
    history: { ...slower, finished: [finished, 0], failed: [failed, 0] },
    ...over,
  })

const on = (branch?: string): string =>
  judgedOn(card('acme/web', { reason: { rule: 'passing', runs: 1, ...(branch ? { branch } : {}) } }))

describe('reasonText', () => {
  it('names the workflow that broke, since when, and how many more are red', () => {
    const since = '2026-12-18T09:00:00Z'
    expect(
      said({ health: 'failing', reason: { rule: 'red', workflow: 'ci', runs: 1, since, branch: 'main' } }),
    ).toBe('ci broke 3 h ago on main')
    expect(
      said({
        health: 'failing',
        reason: { rule: 'red', workflow: 'ci', runs: 2, since, more: 1, branch: 'main' },
      }),
    ).toBe('ci broke 3 h ago on main, 2 red runs, 1 more workflow red')
  })

  it('counts what failed lately on a branch that is green now', () => {
    const branch = 'main'
    expect(said({ health: 'warn', reason: { rule: 'failed_24h', runs: 1, branch } })).toBe(
      '1 run on main failed in the last 24 h',
    )
    expect(said({ health: 'warn', reason: { rule: 'success_rate', runs: 2, of: 9, branch } })).toBe(
      '2 of 9 runs on main failed in 7 days',
    )
  })

  it('counts the green runs without claiming more than was seen', () => {
    expect(passing(1, 1)).toBe('The last run on main passed')
    expect(passing(2, 2)).toBe('Both runs on main passed')
    expect(passing(4, 4)).toBe('All 4 runs on main passed')
    expect(passing(4, 9)).toBe('The last 4 runs on main passed')
  })

  it('names no branch when the runs of every branch were judged, and only the start of a long one', () => {
    expect(said({ health: 'ok', reason: { rule: 'passing', runs: 4, of: 9 } })).toBe('The last 4 runs passed')
    expect(passing(1, 1, 'release/2026.12-platform')).toBe('The last run on release/2026.… passed')
  })

  it('says why there is nothing to judge', () => {
    expect(said({ health: 'unknown' })).toBe('No run in this range')
    expect(said({ health: 'unknown', unread: 'pending' })).toBe('Reading')
    const last_run = runAt('2026-12-18T11:00:00Z')
    expect(said({ health: 'unknown', running: 1, last_run })).toBe('No run has finished yet')
    expect(said({ health: 'unknown', last_run })).toBe('No run passed or failed')
  })

  it('names the branch that was judged, or that there was none', () => {
    expect(on('main')).toContain('runs of main')
    expect(on()).toContain('every branch')
  })
})

describe('countedRuns', () => {
  it('counts what passed or failed, as the bars do, and says of how many', () => {
    expect(countedRuns(ran(28, 23, { runs: 82 }))).toEqual({
      runs: '28',
      ofAll: 'of 82',
      unit: 'runs',
      tip: '28 of 82 runs count here',
    })
  })

  it('says one number when every run counts', () => {
    expect(countedRuns(ran(1_204, 3))).toMatchObject({ runs: '1,204', ofAll: '', unit: 'runs' })
    expect(countedRuns(ran(1, 0))).toMatchObject({ runs: '1', ofAll: '', unit: 'run' })
  })

  it('has no number for a repository that nobody has read', () => {
    expect(countedRuns(card('acme/web', { runs: 0, unread: 'refused' }))).toMatchObject({
      runs: '–',
      ofAll: '',
    })
    expect(countedRuns(card('acme/web', { runs: 3 }))).toMatchObject({ runs: '0', ofAll: 'of 3' })
  })
})

describe('passedShare', () => {
  it('is of the runs that are counted, whatever the default branch did', () => {
    expect(passedShare(ran(28, 23, { success_rate_7d: 100 }))).toEqual({ text: '18%', tone: 'is-bad' })
  })

  it('is a count without a colour while there are too few runs for a share', () => {
    expect(passedShare(ran(1, 0))).toEqual({ text: '1 of 1', tone: '' })
    expect(passedShare(ran(4, 3))).toEqual({ text: '1 of 4', tone: '' })
    expect(passedShare(ran(5, 1)).text).toBe('80%')
  })

  it('is whole only when none failed', () => {
    expect(passedShare(ran(400, 1)).text).toBe('99%')
    expect(passedShare(ran(400, 0)).text).toBe('100%')
    expect(passedShare(card('acme/web'))).toEqual({ text: '–', tone: 'muted' })
  })
})

describe('someNames', () => {
  it('names the first two and counts the rest', () => {
    const cards = ['a/one', 'a/two', 'a/three', 'a/four'].map((r) => card(r))
    expect(someNames(cards)).toEqual({ names: ['one', 'two'], rest: 2 })
  })

  it('names one alone when two are too long for a line, with its middle left out', () => {
    const cards = ['104', '105', '106'].map((n) => card(`a/orders-api-platform-number-${n}`))
    expect(someNames(cards)).toEqual({ names: ['orders-api-…-number-104'], rest: 2 })
  })
})

describe('reposCsv', () => {
  it('has a row for each repository and no figure nobody counted', () => {
    const [head, orders, unread] = reposCsv([
      card('acme/orders', { runs: 8, history: slower, open_prs: 3 }),
      card('acme/new', { runs: 0, unread: 'pending', health: 'unknown' }),
    ]).split(/\r?\n/)
    expect(head?.split(',').slice(0, 2)).toEqual(['repository', 'health'])
    expect(orders).toMatch(/^acme\/orders,Healthy,.*,8,7,1,.*ci,550,508,591,3,/)
    expect(unread).toMatch(/^acme\/new,Not enough data,+$/)
  })
})

describe('changeText', () => {
  it('says both medians, or nothing', () => {
    expect(changeText(card('a/b', { history: slower }))).toBe('9m 51s, was 8m 28s')
    expect(changeText(card('a/b'))).toBeNull()
  })
})
