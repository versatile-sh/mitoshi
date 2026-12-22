import { describe, expect, it } from 'vite-plus/test'
import {
  donePart,
  endedSince,
  endLine,
  followRows,
  isGoing,
  placeLine,
  withFollow,
  withoutFollow,
} from './derive'
import { readFollows } from './read'
import type { Follow, Follows } from './types'

const run = (over: Partial<Follow> = {}): Follow => ({
  repo: 'versatile-sh/vtc',
  id: 7,
  attempt: 1,
  number: 12,
  workflow: 'ci',
  title: 'fix: a race',
  branch: 'fix/race',
  status: 'in_progress',
  conclusion: '',
  startedAt: '2026-12-22T21:10:00Z',
  endedAt: '',
  jobsDone: 3,
  jobsTotal: 12,
  jobsFailed: 0,
  expectedS: 600,
  sinks: [],
  note: '',
  ...over,
})

const ended = (over: Partial<Follow> = {}): Follow =>
  run({ status: 'completed', conclusion: 'success', endedAt: '2026-12-22T21:22:30Z', jobsDone: 12, ...over })

const all = (...follows: Follow[]): Follows => ({ limit: 20, sinks: [], follows })

describe('the followed runs that ended between two answers', () => {
  it('are none on the first answer of a visit', () => {
    expect(endedSince(undefined, all(ended()))).toEqual([])
  })
  it('are the ones that were still going before', () => {
    expect(endedSince(all(run(), run({ id: 8 })), all(ended(), run({ id: 8 })))).toEqual([ended()])
  })
  it('do not repeat a run that had ended already', () => {
    expect(endedSince(all(ended()), all(ended()))).toEqual([])
  })
  it('include a new attempt that ended before the page asked again', () => {
    const again = ended({ attempt: 2, conclusion: 'failure' })
    expect(endedSince(all(ended()), all(again))).toEqual([again])
  })
})

describe('the list of followed runs', () => {
  it('takes a run once and changes it in place', () => {
    const list = withFollow(all(run(), run({ id: 8 })), run({ id: 8, sinks: ['team'] }))
    expect(list.follows.map((f) => [f.id, f.sinks.length])).toEqual([
      [7, 0],
      [8, 1],
    ])
    expect(withFollow(list, run({ id: 9 })).follows[0]?.id).toBe(9)
    expect(withoutFollow(list, { repo: 'versatile-sh/vtc', id: 8 }).follows).toHaveLength(1)
  })
  it('puts the runs that go on before the ones that ended', () => {
    expect(followRows(all(ended(), run({ id: 8 }))).map((f) => f.id)).toEqual([8, 7])
    expect(isGoing(all(ended()))).toBe(false)
    expect(isGoing(all(ended(), run({ id: 8 })))).toBe(true)
  })
})

describe('what is said about a followed run', () => {
  it('names the result, the length and the jobs that failed', () => {
    expect(endLine(ended())).toBe('Succeeded in 12m 30s')
    expect(endLine(ended({ conclusion: 'failure', jobsFailed: 2 }))).toBe(
      'Failed after 12m 30s · 2 of 12 jobs failed',
    )
    expect(endLine(ended({ conclusion: 'cancelled', endedAt: '' }))).toBe('Cancelled')
  })
  it('names the repository and the workflow the title leaves out', () => {
    expect(placeLine(run())).toBe('vtc · ci #12')
    expect(placeLine(run({ title: '' }))).toBe('vtc')
  })
  it('counts nothing as done while the jobs are unknown', () => {
    expect(donePart(run())).toBe(0.25)
    expect(donePart(run({ jobsDone: 0, jobsTotal: 0 }))).toBe(0)
  })
})

describe('the answer of the server', () => {
  it('is read field by field and drops what names no run', () => {
    const read = readFollows({
      limit: 5,
      sinks: [{ name: 'team', kind: 'slack' }, { kind: 'slack' }],
      follows: [
        { repo: 'o/r', id: 4, status: 'completed', conclusion: 'failure', jobs_total: 9, sinks: ['team', 3] },
        { repo: 'o/r' },
        null,
      ],
    })
    expect(read.sinks).toEqual([{ name: 'team', kind: 'slack' }])
    expect(read.follows).toHaveLength(1)
    expect(read.follows[0]).toMatchObject({
      id: 4,
      attempt: 1,
      conclusion: 'failure',
      jobsTotal: 9,
      sinks: ['team'],
    })
  })
  it('is an empty list when it is not what was asked for', () => {
    expect(readFollows('nope')).toEqual({ limit: 20, sinks: [], follows: [] })
  })
})
