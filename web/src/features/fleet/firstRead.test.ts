import { describe, expect, it } from 'vite-plus/test'
import type { RepoSync } from '../../model/types'
import {
  answersOf,
  firstReadOf,
  firstReadShort,
  firstReadText,
  isConnectionProblem,
  pageRead,
  refusalLines,
  stepsOf,
  toldNext,
  toldNothing,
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

describe('stepsOf', () => {
  it('moves on when the runs of a repository arrive, and again when their jobs do', () => {
    const listed: RepoSync = { ...read('o/a'), syncing: true }
    expect([waiting('o/a'), listed, read('o/a')].map((s) => stepsOf([s]))).toEqual([0, 1, 2])
  })
})

const settled = (...started: number[]) => answersOf(started.map((ms) => ({ started: ms, fetching: false })))
const asking = (started: number) => answersOf([{ started, fetching: true }])

describe('toldNext', () => {
  const listed: RepoSync = { ...read('o/a'), syncing: true }
  const nothing = toldNothing('o')

  it('asks nothing again for the first answer about an organization', () => {
    expect(toldNext(null, 'o', [read('o/a')], settled(7)).again).toBe(false)
    expect(toldNext(toldNothing('other'), 'o', [read('o/a')], settled(7)).again).toBe(false)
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

  it('has nothing left to wait for, nor to ask, once newer answers are on screen', () => {
    const told = toldNext(nothing, 'o', [listed], settled(7))
    const caught = toldNext(told, 'o', [listed], settled(9))
    expect(caught).toMatchObject({ again: false, after: null, blank: false })
    expect(toldNext(caught, 'o', [listed], asking(11))).toBe(caught)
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

  it('name the repository GitHub did not find', () => {
    expect(firstReadText(at([refused('o/typo')])).why).toBe(
      'GitHub did not find o/typo, or your token cannot read it.',
    )
  })
})

describe('refusalLines', () => {
  it('joins the repositories of one reason and counts the ones past two', () => {
    expect(refusalLines(['a', 'b', 'c', 'd'].map((r) => ({ repo: `o/${r}`, problem: 'http_403' })))).toEqual([
      'Your token is not allowed to read the Actions runs of o/a, o/b and 2 more.',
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

describe('isConnectionProblem', () => {
  it('is about the token and the network, not about one repository', () => {
    expect(isConnectionProblem([{ repo: 'o/a', problem: 'bad_credentials' }])).toBe(true)
    expect(isConnectionProblem([{ repo: 'o/a', problem: 'http_404' }])).toBe(false)
  })
})
