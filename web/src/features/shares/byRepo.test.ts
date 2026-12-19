import { describe, expect, it } from 'vite-plus/test'
import type { Conclusion, RunSummary } from '../../model/types'
import { failuresByRepo } from './byRepo'
import { runOf } from './fixture'

const run = (repo: string, conclusion: Conclusion): RunSummary => runOf({ repo, conclusion })

describe('failuresByRepo', () => {
  it('counts only failed and timed-out runs, per repository', () => {
    const out = failuresByRepo([
      run('o/a', 'failure'),
      run('o/a', 'timed_out'),
      run('o/b', 'failure'),
      run('o/b', 'success'),
      run('o/c', 'cancelled'),
    ])
    expect(out).toEqual([
      { key: 'o/a', label: 'o/a', value: 2 },
      { key: 'o/b', label: 'o/b', value: 1 },
    ])
  })
})
