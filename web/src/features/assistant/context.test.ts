import { describe, expect, it } from 'vite-plus/test'
import type { Route } from '../../app/route'
import { candidateKey, candidateOf, chipsOf, effectiveContext, startersOf, subjectOf } from './context'

const run: Route = { name: 'run', repo: 'o/r', id: 42, attempt: 2, job: 7 }
const pr: Route = { name: 'pr', repo: 'o/r', number: 9 }
const home: Route = { name: 'overview' }

describe('candidateOf', () => {
  it('reads the repository, run, job and pull request the page is about', () => {
    expect(candidateOf(run, '')).toEqual({ repo: 'o/r', run: { id: 42, attempt: 2 }, job: 7, pr: null })
    expect(candidateOf(pr, '')).toEqual({ repo: 'o/r', run: null, job: null, pr: 9 })
  })

  it('falls back to the remembered repository on a page that has none', () => {
    expect(candidateOf(home, 'a/b')).toEqual({ repo: 'a/b', run: null, job: null, pr: null })
  })
})

describe('candidateKey', () => {
  it('changes when the page moves to another run or job', () => {
    const a = candidateKey(candidateOf(run, ''))
    expect(candidateKey(candidateOf({ ...run, id: 43 }, ''))).not.toBe(a)
    expect(candidateKey(candidateOf({ ...run, job: 8 }, ''))).not.toBe(a)
    expect(candidateKey(candidateOf(run, ''))).toBe(a)
  })
})

describe('effectiveContext', () => {
  const c = candidateOf(run, '')

  it('sends everything the page offers while no chip is removed', () => {
    expect(effectiveContext(c, [], '')).toEqual({ repo: 'o/r', run_id: 42, attempt: 2, job: 7 })
  })

  it('drops a removed job but keeps the run', () => {
    expect(effectiveContext(c, ['job'], '')).toEqual({ repo: 'o/r', run_id: 42, attempt: 2 })
  })

  it('drops the job with the run, since a job belongs to a run', () => {
    expect(effectiveContext(c, ['run'], '')).toEqual({ repo: 'o/r' })
  })

  it('needs another repository once the repository chip is removed, and carries nothing of the old page', () => {
    expect(effectiveContext(c, ['repo'], '')).toBeNull()
    expect(effectiveContext(c, ['repo'], 'x/y')).toEqual({ repo: 'x/y' })
  })

  it('keeps the page identifiers when the same repository is picked again', () => {
    expect(effectiveContext(c, ['repo'], 'o/r')).toEqual({ repo: 'o/r', run_id: 42, attempt: 2, job: 7 })
  })

  it('has no context on a page with no repository at all', () => {
    expect(effectiveContext(candidateOf(home, ''), [], '')).toBeNull()
  })
})

describe('chipsOf', () => {
  it('calls a run and a job by the names of the page, and by their ids where the page has none', () => {
    const ctx = { repo: 'o/r', run_id: 42, attempt: 1, job: 7 }
    const labels = (names = {}) => chipsOf(ctx, names).map((c) => c.label)
    expect(labels({ run: 'Fix the cache key', job: 'e2e (4/8)' })).toEqual([
      'o/r',
      'Fix the cache key',
      'e2e (4/8)',
    ])
    expect(labels()).toEqual(['o/r', 'Run id 42', 'Job id 7'])
  })

  it('labels each identifier and has none without a context', () => {
    expect(chipsOf(null)).toEqual([])
    expect(chipsOf({ repo: 'o/r', run_id: 42, attempt: 2, job: 7, pr: 9 }).map((c) => c.id)).toEqual([
      'repo',
      'run',
      'job',
      'pr',
    ])
    expect(chipsOf({ repo: 'o/r', run_id: 42, attempt: 2 })[1]?.label).toBe('Run id 42, attempt 2')
  })
})

describe('subjectOf', () => {
  it.each([
    ['nothing without a context', null, {}, ''],
    ['the repository alone', { repo: 'o/r' }, {}, 'o/r'],
    ['a pull request', { repo: 'o/r', pr: 9 }, {}, 'pull request #9 of o/r'],
    ['a run without a name', { repo: 'o/r', run_id: 42, attempt: 1 }, {}, 'run id 42 of o/r'],
    [
      'a job of a later attempt by the names of the page',
      { repo: 'o/r', run_id: 42, attempt: 2, job: 7 },
      { run: 'Fix the cache key', job: 'lint' },
      'the job “lint” of attempt 2 of the run “Fix the cache key” of o/r',
    ],
  ])('says %s', (_, ctx, names, words) => {
    expect(subjectOf(ctx, names)).toBe(words)
  })
})

describe('startersOf', () => {
  it('suggests questions that fit the page', () => {
    expect(startersOf(null)).toEqual([])
    expect(startersOf({ repo: 'o/r', pr: 9 })[0]).toMatch(/pull request/)
    expect(startersOf({ repo: 'o/r', run_id: 1, attempt: 1 })[0]).toMatch(/run/)
    expect(startersOf({ repo: 'o/r' }).length).toBeGreaterThan(0)
  })
})
