import { describe, expect, it } from 'vite-plus/test'
import { hhmm } from '../../lib/format'
import type { RepoSync } from '../../model/types'
import {
  answersOf,
  firstReadOf,
  firstReadPanel,
  firstReadShort,
  firstReadText,
  isConnectionProblem,
  neverRan,
  NOT_ASKED,
  pageRead,
  refusalLines,
  refusalsOf,
  stepsOf,
  toldNext,
  toldNothing,
  wayOut,
} from './firstRead'

const waiting = (repo: string): RepoSync => ({ repo, synced_at: null, syncing: true, stored: 0 })
const read = (repo: string): RepoSync => ({
  repo,
  synced_at: '2026-12-22T00:00:00Z',
  syncing: false,
  stored: 4,
})
const refused = (repo: string, problem = 'http_404'): RepoSync => ({
  repo,
  synced_at: null,
  syncing: false,
  stored: 0,
  problem,
})
const UNTIL = new Date('2026-12-23T14:05:00Z')
const held = (repo: string, stale = 'rate_limit'): RepoSync => ({
  repo,
  synced_at: null,
  syncing: false,
  stored: 0,
  stale,
  paused_until: UNTIL.toISOString(),
})
const facts = (syncs: RepoSync[] | undefined, over = {}) => ({
  syncs,
  listing: false,
  unread: false,
  known: syncs?.length ?? 0,
  ...over,
})

const at = (syncs: RepoSync[]) => {
  const r = firstReadOf(facts(syncs))
  if (r === null) throw new Error('no reading')
  return r
}

describe('firstReadOf', () => {
  describe('before the server answered how far it is', () => {
    it('goes by the configuration: nothing read yet is a reading, and no known repository is a listing', () => {
      expect(firstReadOf(facts(undefined, { unread: true, known: 3 }))).toMatchObject({
        state: 'reading',
        total: 3,
        blank: true,
      })
      expect(firstReadOf(facts(undefined, { unread: true, listing: true }))).toMatchObject({
        state: 'listing',
        blank: true,
      })
    })

    it('says nothing when the configuration already had data', () => {
      expect(firstReadOf(facts(undefined, { known: 3 }))).toBeNull()
    })
  })

  describe('while repositories wait for their first reading', () => {
    it('counts the ones that answered and is blank until one can be shown', () => {
      expect(firstReadOf(facts([waiting('o/a'), waiting('o/b')]))).toMatchObject({ done: 0, blank: true })
      expect(firstReadOf(facts([read('o/a'), waiting('o/b')]))).toMatchObject({
        state: 'reading',
        done: 1,
        total: 2,
        blank: false,
      })
    })

    it('stays blank while the only answers are refusals', () => {
      expect(firstReadOf(facts([refused('o/a'), waiting('o/b')]))).toMatchObject({ done: 1, blank: true })
    })

    it('does not count a repository whose stored runs are on screen while it is read again', () => {
      expect(firstReadOf(facts([{ ...waiting('o/a'), stored: 9 }]))).toBeNull()
    })
  })

  describe('while a limit holds it back', () => {
    it('is paused until the limit ends, and blank until one repository was read', () => {
      expect(firstReadOf(facts([held('o/a'), held('o/b')]))).toMatchObject({
        state: 'paused',
        halt: { kind: 'rate_limit', until: UNTIL },
        done: 0,
        total: 2,
        blank: true,
      })
      expect(firstReadOf(facts([read('o/a'), held('o/b')]))).toMatchObject({
        state: 'paused',
        done: 1,
        blank: false,
      })
    })

    it('goes on as long as one repository is still read', () => {
      expect(firstReadOf(facts([held('o/a'), waiting('o/b')]))).toMatchObject({ state: 'reading', done: 0 })
    })

    it('is over for a repository whose stored runs are on screen', () => {
      expect(firstReadOf(facts([{ ...held('o/a'), stored: 9 }]))).toBeNull()
    })
  })

  it('goes on after the known repositories while the server still looks for more', () => {
    expect(firstReadOf(facts([read('o/a')], { listing: true }))).toMatchObject({
      state: 'listing',
      blank: false,
    })
  })

  it('is over once every repository answered, also when one of them has no run', () => {
    expect(firstReadOf(facts([read('o/a'), { ...waiting('o/b'), syncing: false }]))).toBeNull()
  })

  it('is refused only when GitHub refused every repository', () => {
    expect(firstReadOf(facts([refused('o/a')]))).toMatchObject({ state: 'refused', blank: true })
    expect(firstReadOf(facts([refused('o/a'), read('o/b')]))).toBeNull()
  })
})

const page = (...problems: string[]) => {
  const first = at(problems.map((problem, i) => refused(`o/${i}`, problem)))
  return { panel: firstReadPanel(first), ...firstReadText(first) }
}

describe('a page without anything from GitHub', () => {
  it('says that GitHub gave no answer, and never that it refused', () => {
    const slow = page('unreachable')
    expect(slow.panel).toBe('No answer from GitHub')
    expect(slow.title).toBe('This repository was not read')
    expect(slow.why).toContain('did not answer in time')
    expect(slow.why).toContain('keeps trying')
    expect(page('unreachable', 'unreachable').panel).toBe('No answer from GitHub')
  })

  it('says that it refused when it did', () => {
    expect(page('http_404').panel).toBe('GitHub refused')
    expect(page('unreachable', 'bad_credentials').panel).toBe('GitHub refused')
    expect(firstReadPanel({ state: 'reading', done: 0, total: 1, blank: true, refusals: [] })).toBe(
      'First reading',
    )
  })
})

describe('stepsOf', () => {
  it('moves on when the runs of a repository arrive, and again when their jobs do', () => {
    const listed: RepoSync = { ...read('o/a'), syncing: true }
    expect([waiting('o/a'), listed, read('o/a')].map((s) => stepsOf([s]))).toEqual([0, 1, 2])
  })
})

const settled = (...started: number[]) =>
  answersOf(started.map((ms) => ({ started: ms, fetching: false, holds: false })))
const asking = (started: number, holds = false) => answersOf([{ started, fetching: true, holds }])

describe('toldNext', () => {
  const listed: RepoSync = { ...read('o/a'), syncing: true }
  const nothing = toldNothing('o')

  it('asks nothing again for the first answer about an organization', () => {
    expect(toldNext(null, 'o', [read('o/a')], settled(7)).again).toBe(false)
    expect(toldNext(toldNothing('other'), 'o', [read('o/a')], settled(7)).again).toBe(false)
  })

  it('goes on from nothing when only the list of repositories has named the organization', () => {
    const listing = toldNothing('')
    expect(toldNext(listing, 'o', [listed], settled(7))).toMatchObject({ again: true, after: 7, blank: true })
    const told = toldNext(listing, 'o', [waiting('o/a')], settled(7))
    expect(told).toMatchObject({ org: 'o', again: false })
    expect(toldNext(told, 'o', [waiting('o/a')], settled(7))).toBe(told)
    expect(toldNext(listing, '', [], settled(7))).toBe(listing)
  })

  it('has the pages ask again when the runs of a repository arrive, and remembers the answers that lack them', () => {
    expect(toldNext(nothing, 'o', [listed], settled(7))).toMatchObject({ again: true, after: 7, blank: true })
  })

  it('has them ask again for its jobs, with the answers on screen still true', () => {
    const told = toldNext(nothing, 'o', [listed], settled(7))
    expect(toldNext(told, 'o', [read('o/a')], settled(9))).toMatchObject({
      again: true,
      after: null,
      blank: false,
    })
  })

  it('keeps waiting for the runs when their jobs arrive first', () => {
    const told = toldNext(nothing, 'o', [listed], settled(7))
    expect(toldNext(told, 'o', [read('o/a')], settled(7))).toMatchObject({ after: 7, blank: true })
  })

  it('calls the page blank only until it shows a first repository', () => {
    const one = toldNext(nothing, 'o', [read('o/a'), waiting('o/b')], settled(7))
    expect(one.blank).toBe(true)
    expect(toldNext(one, 'o', [read('o/a'), read('o/b')], settled(9)).blank).toBe(false)
    expect(toldNext(nothing, 'o', [refused('o/a'), waiting('o/b')], settled(7)).blank).toBe(false)
  })

  it('stays the same object while nothing moved on', () => {
    const told = toldNext(nothing, 'o', [listed], settled(7))
    expect(toldNext(told, 'o', [{ ...listed }], settled(7))).toBe(told)
    expect(toldNext(told, 'o', [listed], asking(9))).toBe(told)
  })

  it('waits for every answer on screen, also when a newer one of them is there', () => {
    const told = toldNext(nothing, 'o', [listed], settled(5, 7))
    expect(told).toMatchObject({ after: 7, blank: true })
    expect(toldNext(told, 'o', [listed], settled(9, 7))).toBe(told)
    expect(toldNext(told, 'o', [listed], settled(5, 9))).toBe(told)
    expect(toldNext(told, 'o', [listed], settled(9, 10))).toMatchObject({ after: null, blank: false })
  })

  it('lets the page go once every answer it needs has something to show, also while newer ones are read', () => {
    const more = [read('o/a'), waiting('o/b')]
    const overview = { started: 9, fetching: true, holds: true }
    const told = toldNext(nothing, 'o', more, answersOf([{ ...overview, started: 7 }, NOT_ASKED]))
    expect(told).toMatchObject({ again: true, blank: true })
    const lists = { started: 9, fetching: true, holds: false }
    expect(toldNext(told, 'o', more, answersOf([overview, lists])).blank).toBe(true)
    const both = answersOf([overview, { ...lists, holds: true }])
    expect(toldNext(told, 'o', more, both)).toMatchObject({ again: false, blank: false, after: 7 })
    expect(toldNext(told, 'o', [read('o/a'), read('o/b')], both)).toMatchObject({ again: true, blank: false })
  })

  it('never calls a page blank whose answers know the first repository already', () => {
    expect(toldNext(nothing, 'o', [listed], asking(7, true))).toMatchObject({ again: true, blank: false })
  })

  it('has nothing left to wait for, nor to ask, once newer answers are on screen', () => {
    const told = toldNext(nothing, 'o', [listed], settled(7))
    const caught = toldNext(told, 'o', [listed], settled(9))
    expect(caught).toMatchObject({ again: false, after: null, blank: false })
    expect(toldNext(caught, 'o', [listed], asking(11))).toBe(caught)
  })
})

describe('a limit that ends', () => {
  it('has the pages ask again, which is what starts the reading', () => {
    const paused = toldNext(toldNothing('o'), 'o', [held('o/a')], settled(7))
    expect(toldNext(paused, 'o', [held('o/a')], settled(8))).toBe(paused)
    const goesOn = toldNext(paused, 'o', [waiting('o/a')], settled(9))
    expect(goesOn).not.toBe(paused)
    expect(goesOn).toMatchObject({ again: true })
  })
})

describe('pageRead', () => {
  const syncs = [read('o/a')]
  const told = toldNext(toldNothing('o'), 'o', syncs, settled(7))

  it('stays on the reading, and blank, until the answers asked for after it are on screen', () => {
    expect(pageRead(null, told, syncs, settled(7))).toMatchObject({ state: 'reading', blank: true })
    expect(pageRead(null, told, syncs, asking(9))).toMatchObject({ blank: true })
    expect(pageRead(null, told, syncs, settled(9))).toBeNull()
  })

  it('keeps the page blank while the first repository is on its way and others are still read', () => {
    const more = [read('o/a'), waiting('o/b')]
    const first = toldNext(toldNothing('o'), 'o', more, settled(7))
    expect(pageRead(at(more), first, more, settled(7))).toMatchObject({ done: 1, total: 2, blank: true })
    expect(pageRead(at(more), first, more, settled(9))).toMatchObject({ done: 1, total: 2, blank: false })
  })

  it('shows the page with the first answer that has a repository, also while the next one is on its way', () => {
    const both = [read('o/a'), read('o/b')]
    const one = toldNext(toldNothing('o'), 'o', [read('o/a'), waiting('o/b')], settled(7))
    const next = toldNext(one, 'o', both, asking(9))
    expect(pageRead(null, next, both, asking(11))).toMatchObject({ state: 'reading', blank: true })
    const newer = asking(11, true)
    expect(pageRead(null, toldNext(next, 'o', both, newer), both, newer)).toMatchObject({
      state: 'reading',
      blank: false,
    })
  })

  it('never hides a page again when it is refreshed later', () => {
    const caught = toldNext(told, 'o', syncs, settled(9))
    expect(pageRead(null, caught, syncs, asking(11))).toBeNull()
    expect(pageRead(null, null, syncs, asking(0))).toBeNull()
  })
})

describe('the words of a first reading', () => {
  it('tell how far it is, in the top bar and in the page', () => {
    const r = at([read('o/a'), waiting('o/b'), waiting('o/c')])
    expect(firstReadShort(r)).toBe('Reading 1 of 3')
    expect(firstReadText(r).why).toContain('1 of 3 repositories read')
  })

  it('speak of one repository in the singular', () => {
    expect(firstReadText(at([waiting('o/a')])).title).toBe('Reading your repository')
  })

  it('say until when a limit holds it back, and never that there are no runs', () => {
    const one = at([held('o/a')])
    expect(firstReadPanel(one)).toBe('First reading paused')
    expect(firstReadShort(one)).toBe(`Paused until ${hhmm(UNTIL)}`)
    expect(firstReadText(one)).toEqual({
      title: 'This repository is not read yet',
      why: `GitHub takes no more requests until ${hhmm(UNTIL)}. The reading goes on by itself then.`,
    })
    expect(firstReadText(at([read('o/a'), held('o/b', 'budget')]))).toEqual({
      title: '1 of 2 repositories read',
      why: `Mitoshi spent its share of your GitHub limit. The reading goes on by itself at ${hhmm(UNTIL)}.`,
    })
  })

  it('name the repository GitHub did not find', () => {
    expect(firstReadText(at([refused('o/typo')])).why).toBe(
      'GitHub did not find o/typo, or your token cannot read it.',
    )
  })
})

describe('refusalLines', () => {
  it('joins the repositories of one reason and counts the ones past two', () => {
    expect(
      refusalLines(['a', 'b', 'c', 'd'].map((r) => ({ repo: `o/${r}`, problem: 'no_permission' }))),
    ).toEqual([
      'The token is not allowed to read the Actions runs of o/a, o/b and 2 more. Give it the right to read Actions, then try again.',
    ])
  })

  it('names the organizations whose single sign-on keeps the token out, each once', () => {
    expect(
      refusalLines(['acme/web', 'acme/api', 'beta/app'].map((repo) => ({ repo, problem: 'sso_required' }))),
    ).toEqual([
      'The single sign-on (SSO) of acme and beta has not let the token in yet. Allow it on GitHub, then try again.',
    ])
  })

  it('gives the words of GitHub where it has no words of its own', () => {
    const refusals = refusalsOf([
      { ...refused('o/a', 'http_403'), words: 'Your address is not allowed.' },
      { ...refused('o/b', 'http_403'), words: 'Your address is not allowed.' },
      refused('p/c', 'http_403'),
    ])
    expect(refusalLines(refusals)).toEqual([
      'GitHub does not let the token read the Actions runs of o/a and o/b. It says: Your address is not allowed.',
      'GitHub does not let the token read the Actions runs of p/c.',
    ])
  })

  it('has one sentence for each reason', () => {
    expect(
      refusalLines([
        { repo: 'o/a', problem: 'http_404' },
        { repo: 'o/b', problem: 'http_500' },
      ]),
    ).toEqual([
      'GitHub did not find o/a, or your token cannot read it.',
      'GitHub answered with error 500 for o/b.',
    ])
  })
})

describe('wayOut', () => {
  const tokens = 'https://github.com/settings/personal-access-tokens'
  const allow = 'https://github.com/orgs/acme/sso?authorization_request=once'
  const of = (over: Partial<RepoSync>) => wayOut(refusalsOf([{ ...refused('acme/web'), ...over }]), tokens)

  it('leads to the page where the token is let in, or to the guide when GitHub named none', () => {
    expect(of({ problem: 'sso_required', allow_url: allow })).toEqual({
      kind: 'github',
      to: allow,
      label: 'Allow the token on GitHub',
    })
    expect(of({ problem: 'sso_required' })).toMatchObject({ kind: 'guide', guide: '13-troubleshooting' })
  })

  it('leads a token without the right to the page that gives it, unless the token is not theirs', () => {
    expect(of({ problem: 'no_permission' })).toMatchObject({ kind: 'github', to: tokens })
    expect(wayOut([{ repo: 'acme/web', problem: 'no_permission' }], '')).toMatchObject({
      kind: 'settings',
      tab: 'general',
    })
  })

  it('leads a refused token to the connection, and a mistyped name to the list', () => {
    expect(of({ problem: 'bad_credentials' })).toMatchObject({ kind: 'settings', tab: 'tokens' })
    expect(of({ problem: 'http_404' })).toMatchObject({ kind: 'settings', tab: 'general' })
  })
})

const idle = (repo: string, over: Partial<RepoSync> = {}): RepoSync => ({
  repo,
  synced_at: null,
  syncing: false,
  stored: 0,
  ...over,
})

describe('neverRan', () => {
  it('names the repositories when GitHub has no run of any of them', () => {
    expect(
      neverRan([idle('ana/notes'), idle('ana/dotfiles', { synced_at: '2026-01-02T03:04:05Z' })]),
    ).toEqual(['ana/notes', 'ana/dotfiles'])
  })

  it('says nothing as long as one of them has a run, is being read or could not be read', () => {
    for (const over of [{ stored: 1 }, { syncing: true }, { problem: 'http_404' }, { stale: 'budget' }])
      expect(neverRan([idle('ana/notes'), idle('ana/web', over)])).toBeNull()
    expect(neverRan([])).toBeNull()
    expect(neverRan(undefined)).toBeNull()
  })
})

describe('isConnectionProblem', () => {
  it('is about the token and the network, not about one repository', () => {
    expect(isConnectionProblem([{ repo: 'o/a', problem: 'bad_credentials' }])).toBe(true)
    expect(isConnectionProblem([{ repo: 'o/a', problem: 'http_404' }])).toBe(false)
  })
})
