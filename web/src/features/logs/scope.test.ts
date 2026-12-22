import { describe, expect, it } from 'vite-plus/test'
import type { Variables } from '../../app/variables'
import { coverageLine } from './LogSearch'
import { countsOthers, QUERY_LIMIT, scopedQuery } from './scope'

const vars = (over: Partial<Variables>): Variables => ({
  repo: [],
  workflow: [],
  branch: [],
  event: [],
  actor: [],
  ref: [],
  ...over,
})

describe('scopedQuery', () => {
  it('asks the server for every picked repository and workflow', () => {
    expect(scopedQuery('level:error', vars({ repo: ['o/a', 'o/b'], workflow: ['build and test'] }))).toBe(
      'level:error repo:o/a repo:o/b workflow:"build and test"',
    )
    expect(scopedQuery('', vars({}))).toBe('')
  })

  it('leaves a field alone when the query names it, because two values of a field are alternatives', () => {
    expect(scopedQuery('repo:o/c', vars({ repo: ['o/a'], workflow: ['ci'] }))).toBe('repo:o/c workflow:ci')
    expect(scopedQuery('-repo:o/c', vars({ repo: ['o/a'] }))).toBe('-repo:o/c repo:o/a')
  })

  it('sends the query alone when the picks would make it longer than the server takes', () => {
    const repo = Array.from({ length: 60 }, (_, i) => `organization/repository-${i}`)
    expect(scopedQuery('timeout', vars({ repo }))).toBe('timeout')
    expect(scopedQuery('timeout', vars({ repo: repo.slice(0, 5) })).length).toBeLessThanOrEqual(QUERY_LIMIT)
  })
})

describe('countsOthers', () => {
  const fields = {
    repo: [
      { value: 'o/a', count: 3 },
      { value: 'o/ab', count: 1 },
    ],
  }

  it('finds a repository that only shares a part of its name with the picked one', () => {
    expect(countsOthers(fields, vars({ repo: ['o/a'] }))).toBe(true)
    expect(countsOthers(fields, vars({ repo: ['o/a', 'o/ab'] }))).toBe(false)
  })

  it('takes the totals as they are when nothing is picked', () => {
    expect(countsOthers(fields, vars({}))).toBe(false)
    expect(countsOthers({}, vars({ workflow: ['ci'] }))).toBe(false)
  })
})

describe('coverageLine', () => {
  const coverage = {
    source: 'cache',
    runs_scanned: 88,
    jobs_searched: 96,
    jobs_not_cached: 316,
    truncated: false,
  }

  it('says how many job logs were searched and how many are missing', () => {
    expect(coverageLine(coverage)).toBe('Searched 96 job logs of 88 runs; 316 more are not here.')
    expect(coverageLine({ ...coverage, jobs_not_cached: 1 })).toContain('1 more is not here')
    expect(coverageLine({ ...coverage, jobs_not_cached: 0 })).toBe('Searched 96 job logs of 88 runs.')
  })

  it('says when only the newest runs were looked at', () => {
    expect(coverageLine({ ...coverage, truncated: true })).toContain('of the newest 88 runs')
  })
})
