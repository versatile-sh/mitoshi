import { describe, expect, it } from 'vite-plus/test'
import {
  branchRunsUrl,
  commitRuns,
  commitState,
  inConflict,
  noRunReason,
  pickRun,
  prRouteOf,
  ranOnHead,
  runRouteOf,
  withHeadRuns,
  type PrRoute,
} from './pipeline'
import {
  goingRun,
  inConflictContext as conflict,
  listedRun as run,
  prCheck,
  prCommit as commit,
  prDetail as detail,
  prSummary as summary,
} from './testData'

describe('the place in a run that a pull request shows', () => {
  const at: PrRoute = {
    name: 'pr',
    repo: 'o/r',
    number: 7,
    tab: 'timeline',
    run: 5,
    job: 9,
    step: 2,
    line: 40,
  }

  it('is the one that the page of the run would have for it', () => {
    expect(runRouteOf(at, { id: 5, attempt: 2 })).toEqual({
      name: 'run',
      repo: 'o/r',
      id: 5,
      attempt: 2,
      tab: 'graph',
      job: 9,
      step: 2,
      line: 40,
    })
  })

  it('comes back to the pull request, on the picture that is open', () => {
    const there = runRouteOf(at, { id: 5, attempt: 2 })
    expect(prRouteOf(at, there)).toEqual(at)
    expect(prRouteOf({ ...at, tab: 'pipeline' }, { ...there, tab: 'jobs', pane: 'steps' })).toEqual({
      ...at,
      tab: 'pipeline',
      pane: 'steps',
    })
  })

  it('has no job left once the job is closed', () => {
    const { job: _job, step: _step, line: _line, ...closed } = runRouteOf(at, { id: 5, attempt: 2 })
    expect(prRouteOf(at, closed)).toEqual({ name: 'pr', repo: 'o/r', number: 7, tab: 'timeline', run: 5 })
  })
})

describe('commitRuns', () => {
  it('keeps the newest run of each workflow that did something, and folds the others', () => {
    const c = commitRuns(
      commit([
        run(6, 'ci', { conclusion: 'cancelled' }),
        run(5, 'ci', { conclusion: 'failure' }),
        run(4, 'ci'),
        run(3, 'lint'),
      ]),
    )
    expect(c.main.map((r) => r.id)).toEqual([5, 3])
    expect(c.rest.map((r) => r.id)).toEqual([6, 4])
  })

  it('shows the newest one of a workflow that never got to run', () => {
    const c = commitRuns(
      commit([run(2, 'ci', { conclusion: 'skipped' }), run(1, 'ci', { conclusion: 'cancelled' })]),
    )
    expect(c.main.map((r) => r.id)).toEqual([2])
  })

  it('orders by what needs a look: failed, running, cancelled, passed, skipped', () => {
    const c = commitRuns(
      commit([
        run(1, 'bench', { conclusion: 'skipped' }),
        run(2, 'lint'),
        run(3, 'docs', { conclusion: 'cancelled' }),
        goingRun(4, 'e2e'),
        run(5, 'unit', { conclusion: 'timed_out' }),
      ]),
    )
    expect(c.main.map((r) => r.workflow)).toEqual(['unit', 'e2e', 'docs', 'lint', 'bench'])
  })
})

describe('commitState', () => {
  it('does not call a commit green when its main workflow was cancelled', () => {
    const c = commitRuns(commit([run(2, 'ci', { conclusion: 'cancelled' }), run(1, 'gate')]))
    expect(commitState(c)).toEqual({ status: 'completed', conclusion: 'cancelled' })
  })
  it('ignores a skipped workflow beside one that passed', () => {
    const c = commitRuns(commit([run(2, 'bench', { conclusion: 'skipped' }), run(1, 'ci')]))
    expect(commitState(c)?.conclusion).toBe('success')
  })
  it('is null when nothing ran', () => {
    expect(commitState(commitRuns(commit([])))).toBeNull()
  })
})

describe('pickRun', () => {
  const commits = [
    commitRuns(commit([], { head: true })),
    commitRuns(commit([run(9, 'ci', { conclusion: 'cancelled' }), run(8, 'ci', { conclusion: 'failure' })])),
  ]
  it('opens the first run of the newest commit that has any', () => {
    expect(pickRun(commits)?.id).toBe(8)
  })
  it('opens the run asked for, folded ones included', () => {
    expect(pickRun(commits, 9)?.id).toBe(9)
  })
  it('falls back when the run asked for is not of this branch', () => {
    expect(pickRun(commits, 77)?.id).toBe(8)
  })
  it('is undefined on a branch without a run', () => {
    expect(pickRun([commitRuns(commit([]))])).toBeUndefined()
  })
})

describe('ranOnHead', () => {
  it('is false when only another app reported a check', () => {
    expect(ranOnHead(detail({ checks: [prCheck(1, 'config', { app: 'Dependabot' })] }))).toBe(false)
  })
  it('is true when a check belongs to a run, even one this server does not follow', () => {
    expect(ranOnHead(detail({ checks: [prCheck(1, 'build', { run_id: 5 })] }))).toBe(true)
  })
})

describe('withHeadRuns', () => {
  const branch = {
    branch: 'feat/x',
    more: false,
    commits: [
      commit([run(3, 'ci'), run(2, 'ci', { conclusion: 'cancelled' })], { head: true }),
      commit([run(1, 'ci')]),
    ],
  }
  it('takes the runs of the latest commit from the branch when the detail has none', () => {
    expect(withHeadRuns(detail(), branch).runs.map((r) => r.id)).toEqual([3])
  })
  it('leaves a detail with runs as it is', () => {
    const d = detail({ runs: [run(7, 'ci')] })
    expect(withHeadRuns(d, branch)).toBe(d)
  })
})

describe('noRunReason', () => {
  it('names the conflict of an open pull request', () => {
    expect(inConflict(conflict)).toBe(true)
    expect(noRunReason(summary(), conflict)).toBe(
      'The branch conflicts with main, and GitHub starts no pull request workflow until the conflict is resolved.',
    )
  })
  it('lists the usual causes when GitHub names none', () => {
    expect(noRunReason(summary(), undefined)).toContain('wait for a label')
    expect(noRunReason(summary({ state: 'merged' }), conflict)).not.toContain('conflict')
  })
})

describe('branchRunsUrl', () => {
  it('points at the runs of the branch on the host of the pull request', () => {
    expect(branchRunsUrl(summary({ url: 'https://git.corp.example/o/r/pull/7/files' }))).toBe(
      'https://git.corp.example/o/r/actions?query=branch%3Afeat%2Fx',
    )
  })
})
