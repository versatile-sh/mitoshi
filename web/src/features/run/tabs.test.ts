import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute, type Route } from '../../app/route'
import {
  paneOf,
  resolveTab,
  withFailure,
  withFinding,
  withJob,
  withPane,
  withPipelineJob,
  withoutFailure,
  withoutJob,
  withTab,
  withTabAlone,
  type RunRoute,
} from './tabs'

const run = (over: Partial<RunRoute> = {}): RunRoute => ({
  name: 'run',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  ...over,
})

const roundTrip = (r: Route): Route => parseRoute(href(r))

describe('resolveTab', () => {
  it('defaults to the summary', () => {
    expect(resolveTab(run(), true)).toBe('summary')
  })
  it('defaults to the failures of a finished failed run', () => {
    expect(resolveTab(run(), true, true)).toBe('failures')
  })
  it('keeps an explicit summary tab on a failed run', () => {
    expect(resolveTab(run({ tab: 'summary' }), true, true)).toBe('summary')
    const back = roundTrip(withTab(run({ tab: 'failures' }), 'summary', undefined, true))
    expect(back.name === 'run' ? resolveTab(back, false, true) : null).toBe('summary')
  })
  it('opens a job on the jobs tab, also when the link points inside its log', () => {
    expect(resolveTab(run({ job: 3 }), false)).toBe('jobs')
    expect(resolveTab(run({ job: 3, line: 9 }), false)).toBe('jobs')
    expect(resolveTab(run({ job: 3, step: 2 }), false, true)).toBe('jobs')
  })
  it('lets an explicit tab win, and drops shards when there are none', () => {
    expect(resolveTab(run({ tab: 'graph', job: 3 }), false)).toBe('graph')
    expect(resolveTab(run({ tab: 'shards' }), false)).toBe('summary')
    expect(resolveTab(run({ tab: 'shards' }), true)).toBe('shards')
  })
  it('opens the list of jobs in place of a workflow file that the run does not have', () => {
    expect(resolveTab(run({ tab: 'workflow' }), false, true, false)).toBe('jobs')
    expect(resolveTab(run({ tab: 'workflow' }), false, true, true)).toBe('workflow')
  })
})

describe('the Tests tab', () => {
  it('is there for every run, so a run without a report says how to add one', () => {
    expect(resolveTab(run({ tab: 'tests' }), false)).toBe('tests')
    expect(resolveTab(run({ tab: 'tests' }), false, true)).toBe('tests')
  })
})

describe('withFinding', () => {
  it('keeps the open finding in the address, and closes it without leaving the tab', () => {
    const open = withFinding(run({ tab: 'insights', job: 7 }), 'PAR001:9f2a')
    expect(roundTrip(open)).toEqual(run({ tab: 'insights', job: 7, open: ['PAR001:9f2a'] }))
    expect(withFinding(open)).toEqual(run({ tab: 'insights', job: 7 }))
  })
})

describe('withFailure', () => {
  it('keeps the open failure and the job of its log in the address, and closes it without leaving the tab', () => {
    const open = withFailure(run({ tab: 'failures', job: 3, step: 2, line: 9 }), 'f:16aa', 7)
    expect(roundTrip(open)).toEqual(run({ tab: 'failures', job: 7, open: ['f:16aa'] }))
    expect(withoutFailure(open)).toEqual(run({ tab: 'failures' }))
  })
  it('names the log when a small screen shows it alone', () => {
    expect(roundTrip(withFailure(run({ tab: 'failures' }), 'f:16aa', 7, 'logs'))).toEqual(
      run({ tab: 'failures', job: 7, pane: 'logs', open: ['f:16aa'] }),
    )
  })
  it('leaves the job for the other tabs and does not pass the failure on as a group', () => {
    const open = withFailure(run({ tab: 'failures' }), 'f:16aa', 7)
    expect(withTab(open, 'jobs')).toEqual(run({ tab: 'jobs', job: 7 }))
    expect(withJob(open, 8)).toEqual(run({ tab: 'jobs', job: 8 }))
  })
})

describe('withTab', () => {
  it('keeps the selected job across tabs so coming back finds it', () => {
    const jobs = withTab(run({ tab: 'jobs', job: 7 }), 'insights')
    expect(jobs).toEqual(run({ tab: 'insights', job: 7 }))
    expect(withTab(jobs, 'jobs')).toEqual(run({ tab: 'jobs', job: 7 }))
  })
  it('drops the log position and the pane, which belong to one tab', () => {
    expect(withTab(run({ job: 7, step: 2, line: 40 }), 'jobs')).toEqual(run({ tab: 'jobs', job: 7 }))
    expect(withTab(run({ tab: 'jobs', job: 7, pane: 'logs' }), 'graph')).toEqual(
      run({ tab: 'graph', job: 7 }),
    )
  })
  it('writes the summary explicitly when a job is selected, or the job link would reopen on the jobs tab', () => {
    const summary = withTab(run({ tab: 'jobs', job: 7 }), 'summary')
    expect(summary).toEqual(run({ tab: 'summary', job: 7 }))
    const back = roundTrip(summary)
    expect(back.name === 'run' ? resolveTab(back, false) : null).toBe('summary')
  })
  it('pins the job on screen when the jobs tab opens, so a live run cannot swap it', () => {
    expect(withTab(run(), 'jobs', 9)).toEqual(run({ tab: 'jobs', job: 9 }))
  })
  it('lets the selected job win over the one on screen', () => {
    expect(withTab(run({ job: 7 }), 'jobs', 9)).toEqual(run({ tab: 'jobs', job: 7 }))
  })
  it('does not pin a job for the other tabs', () => {
    expect(withTab(run(), 'insights', 9)).toEqual(run({ tab: 'insights' }))
    expect(href(withTab(run({ tab: 'insights' }), 'summary', 9))).toBe('/run/o/r/1/1')
  })
  it('leaves the summary url clean when no job is selected', () => {
    expect(href(withTab(run({ tab: 'insights' }), 'summary'))).toBe('/run/o/r/1/1')
  })
})

describe('withTabAlone', () => {
  it('opens a list with none of its rows picked', () => {
    expect(withTabAlone(run(), 'jobs')).toEqual(run({ tab: 'jobs' }))
    expect(withTabAlone(run({ tab: 'insights', open: ['a'] }), 'failures')).toEqual(run({ tab: 'failures' }))
  })
  it('leaves a job that was picked in another tab behind', () => {
    expect(withTabAlone(run({ tab: 'graph', job: 7, step: 2 }), 'jobs')).toEqual(run({ tab: 'jobs' }))
  })
  it('writes the summary explicitly for a run that opens on its failures', () => {
    expect(withTabAlone(run({ tab: 'failures' }), 'summary', true)).toEqual(run({ tab: 'summary' }))
    expect(withTabAlone(run({ tab: 'failures' }), 'summary')).toEqual(run())
  })
})

describe('withJob', () => {
  it('selects the job on the jobs tab and drops the old log position', () => {
    expect(withJob(run({ job: 5, step: 2, line: 9 }), 7)).toEqual(run({ tab: 'jobs', job: 7 }))
  })
  it('opens a job from another tab on its steps', () => {
    expect(withJob(run({ tab: 'insights' }), 7)).toEqual(run({ tab: 'jobs', job: 7 }))
  })
  it('keeps the logs pane when the caller asks, so flipping through jobs stays on logs', () => {
    expect(withJob(run({ tab: 'jobs', job: 5, pane: 'logs' }), 7, 'logs')).toEqual(
      run({ tab: 'jobs', job: 7, pane: 'logs' }),
    )
    expect(withJob(run({ tab: 'jobs', job: 5, pane: 'logs' }), 7, 'steps')).toEqual(
      run({ tab: 'jobs', job: 7 }),
    )
  })
  it('keeps the matrix groups the reader opened, so that no other group moves', () => {
    expect(withJob(run({ tab: 'jobs', open: ['a', 'b'], shut: ['c'] }), 7)).toEqual(
      run({ tab: 'jobs', job: 7, open: ['a', 'b'], shut: ['c'] }),
    )
  })
  it('does not take the open finding of the Insights tab for a group', () => {
    expect(withJob(run({ tab: 'insights', open: ['finding-1'] }), 7)).toEqual(run({ tab: 'jobs', job: 7 }))
  })
})

describe('withoutJob', () => {
  it('leaves the list of jobs alone with its groups', () => {
    expect(withoutJob(run({ tab: 'jobs', job: 7, pane: 'logs', step: 2, open: ['a'] }))).toEqual(
      run({ tab: 'jobs', open: ['a'] }),
    )
  })
})

describe('withPane', () => {
  it('makes the effective job explicit and writes only the logs pane', () => {
    expect(withPane(run({ tab: 'jobs' }), 7, 'logs')).toEqual(run({ tab: 'jobs', job: 7, pane: 'logs' }))
    expect(withPane(run({ tab: 'jobs', job: 7 }), 7, 'tests')).toEqual(
      run({ tab: 'jobs', job: 7, pane: 'tests' }),
    )
    expect(withPane(run({ tab: 'jobs', job: 7, pane: 'tests' }), 7, 'steps')).toEqual(
      run({ tab: 'jobs', job: 7 }),
    )
    expect(withPane(run({ tab: 'jobs', job: 7, pane: 'logs' }), 7, 'steps')).toEqual(
      run({ tab: 'jobs', job: 7 }),
    )
  })
  it('opens the log at a step or a line, and forgets the place when the reader leaves the log', () => {
    const reading = run({ tab: 'jobs', job: 7, pane: 'logs', step: 3, line: 40 })
    expect(withPane(run({ tab: 'jobs', job: 7 }), 7, 'logs', { step: 3, line: 40 })).toEqual(reading)
    expect(withPane(reading, 7, 'steps')).toEqual(run({ tab: 'jobs', job: 7 }))
  })
  it('stays on the canvas or the timeline the panel is open beside', () => {
    expect(withPane(run({ tab: 'graph', job: 7, open: ['a'] }), 7, 'logs', { step: 3 })).toEqual(
      run({ tab: 'graph', job: 7, pane: 'logs', step: 3, open: ['a'] }),
    )
    expect(withPane(run({ tab: 'tests' }), 7, 'logs')).toEqual(run({ tab: 'jobs', job: 7, pane: 'logs' }))
  })
})

describe('paneOf', () => {
  it('shows steps by default and the logs when the link points inside the log of that job', () => {
    expect(paneOf(run({ tab: 'jobs', job: 7 }), 7)).toBe('steps')
    expect(paneOf(run({ job: 7, line: 9 }), 7)).toBe('logs')
    expect(paneOf(run({ job: 7, line: 9 }), 8)).toBe('steps')
  })
  it('lets the chosen pane win', () => {
    expect(paneOf(run({ job: 7, line: 9, pane: 'steps' }), 7)).toBe('steps')
    expect(paneOf(run({ tab: 'jobs', job: 7, pane: 'logs' }), 7)).toBe('logs')
  })
})

describe('run routes in the url', () => {
  it('round-trips the tab, the job, the log position and the pane', () => {
    const routes: Route[] = [
      run(),
      run({ tab: 'insights' }),
      run({ tab: 'summary', job: 7 }),
      run({ tab: 'jobs', job: 7 }),
      run({ tab: 'jobs', job: 7, pane: 'logs' }),
      run({ job: 7, step: 2, line: 40 }),
      run({ tab: 'failures', job: 7, step: 2, line: 40 }),
    ]
    for (const r of routes) expect(roundTrip(r)).toEqual(r)
  })
  it('ignores a tab or a pane it does not know', () => {
    expect(parseRoute('/run/o/r/1/1?tab=nope&pane=nope')).toEqual(run())
  })
})

describe('withPipelineJob', () => {
  it('picks a job and stays on the view the reader is on', () => {
    expect(withPipelineJob(run({ tab: 'graph' }), 7)).toEqual(run({ tab: 'graph', job: 7 }))
    expect(withPipelineJob(run({ tab: 'canvas' }), 7)).toEqual(run({ tab: 'canvas', job: 7 }))
    expect(resolveTab(withPipelineJob(run(), 7), false)).toBe('canvas')
  })
  it('points at one step of the job', () => {
    expect(withPipelineJob(run({ tab: 'canvas', job: 7, step: 2 }), 7, 4)).toEqual(
      run({ tab: 'canvas', job: 7, step: 4 }),
    )
  })
  it('keeps the view of the panel from one job to the next', () => {
    expect(
      withPipelineJob(run({ tab: 'canvas', job: 7, pane: 'logs', step: 2 }), 8, undefined, 'logs'),
    ).toEqual(run({ tab: 'canvas', job: 8, pane: 'logs' }))
  })
  it('clears the pick with no job, and its step with it', () => {
    expect(withPipelineJob(run({ tab: 'graph', job: 7, step: 3 }), undefined)).toEqual(run({ tab: 'graph' }))
    expect(withPipelineJob(run({ tab: 'graph', job: 7 }), undefined, 3)).toEqual(run({ tab: 'graph' }))
  })
  it('keeps the matrix groups the reader opened or shut, and drops the log position', () => {
    const next = withPipelineJob(run({ tab: 'graph', open: ['a'], shut: ['b'], step: 2, line: 4 }), 7)
    expect(next).toEqual(run({ tab: 'graph', job: 7, open: ['a'], shut: ['b'] }))
  })
  it('survives the address round trip', () => {
    expect(roundTrip(withPipelineJob(run({ tab: 'graph', open: ['a'] }), 7, 3))).toEqual(
      run({ tab: 'graph', job: 7, step: 3, open: ['a'] }),
    )
  })
})

describe('failure card link', () => {
  it('opens the failures tab on the failed job and line', () => {
    const r = parseRoute(href({ ...run(), tab: 'failures', job: 2, step: 4, line: 262 }))
    if (r.name !== 'run') throw new Error('not a run route')
    expect(resolveTab(r, false)).toBe('failures')
    expect(r).toMatchObject({ job: 2, step: 4, line: 262 })
  })
})
