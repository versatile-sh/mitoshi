import { describe, expect, it } from 'vite-plus/test'
import type { RepoSync } from '../../model/types'
import {
  catchingUp,
  firstReadOf,
  firstReadShort,
  firstReadText,
  isConnectionProblem,
  refusalLines,
  stepsOf,
  toldNext,
  type Told,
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

describe('toldNext', () => {
  const listed: RepoSync = { ...read('o/a'), syncing: true }
  const nothing: Told = { org: 'o', answered: 0, steps: 0, again: false, after: null }

  it('asks nothing again for the first answer about an organization', () => {
    expect(toldNext(null, 'o', [read('o/a')], 7).again).toBe(false)
    expect(toldNext({ ...nothing, org: 'other' }, 'o', [read('o/a')], 7).again).toBe(false)
  })

  it('has the pages ask again when the runs of a repository arrive, and remembers the overview that lacks them', () => {
    expect(toldNext(nothing, 'o', [listed], 7)).toMatchObject({ again: true, after: 7 })
  })

  it('has them ask again for its jobs, with the overview on screen still true', () => {
    const told = toldNext(nothing, 'o', [listed], 7)
    expect(toldNext(told, 'o', [read('o/a')], 9)).toMatchObject({ again: true, after: null })
  })

  it('stays the same object while nothing moved on', () => {
    const told = toldNext(nothing, 'o', [listed], 7)
    expect(toldNext(told, 'o', [{ ...listed }], 9)).toBe(told)
  })
})

describe('catchingUp', () => {
  const told: Told = { org: 'o', answered: 1, steps: 1, again: true, after: 7 }

  it('goes on until an overview asked for after the last reading is on screen', () => {
    expect(catchingUp(told, [read('o/a')], { started: 7, fetching: false })).toMatchObject({ blank: false })
    expect(catchingUp(told, [read('o/a')], { started: 9, fetching: true })).not.toBeNull()
    expect(catchingUp(told, [read('o/a')], { started: 9, fetching: false })).toBeNull()
  })

  it('has nothing to wait for when no repository was read since', () => {
    expect(catchingUp({ ...told, after: null }, [read('o/a')], { started: 7, fetching: true })).toBeNull()
    expect(catchingUp(null, [read('o/a')], { started: 0, fetching: true })).toBeNull()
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
