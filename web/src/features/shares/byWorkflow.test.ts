import { describe, expect, it } from 'vite-plus/test'
import type { Conclusion, RunSummary } from '../../model/types'
import { splitByWorkflow } from './byWorkflow'
import { runOf } from './fixture'

const run = (repo: string, workflow: string, conclusion: Conclusion): RunSummary =>
  runOf({ repo, workflow, conclusion })

describe('splitByWorkflow', () => {
  const split = splitByWorkflow([
    run('o/a', 'ci', 'success'),
    run('o/a', 'ci', 'success'),
    run('o/a', 'ci', 'success'),
    run('o/a', 'release', 'success'),
    run('o/b', 'ci', 'failure'),
    run('o/b', 'ci', 'timed_out'),
    run('o/b', 'ci', 'cancelled'),
    run('o/b', 'nightly', 'failure'),
  ])

  it('puts the workflow with most failures first, then the one that ran most', () => {
    expect(split.map((s) => s.key)).toEqual(['o/b/ci', 'o/b/nightly', 'o/a/ci', 'o/a/release'])
  })

  it('keeps workflows of one name apart by their repository', () => {
    expect(split.filter((s) => s.workflow === 'ci').map((s) => [s.repo, s.runs])).toEqual([
      ['o/b', 3],
      ['o/a', 3],
    ])
  })

  it('counts a timeout as a failure and starts every bar with the failures', () => {
    expect(split[0]?.failed).toBe(2)
    expect(split[0]?.ended.map((e) => [e.key, e.value])).toEqual([
      ['failed', 2],
      ['other', 1],
      ['passed', 0],
      ['running', 0],
    ])
  })
})
