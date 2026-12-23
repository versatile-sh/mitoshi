import { describe, expect, it } from 'vite-plus/test'
import { underWorkflow } from '../../lib/workflow'
import type { RunSummary } from '../../model/types'
import {
  defaultHealth,
  flakyOf,
  greenTile,
  inFlightOf,
  redEpisodes,
  redNow,
  timeToGreen,
  wasteOf,
} from './ci'

const T0 = Date.parse('2026-12-18T00:00:00Z')

let seq = 0
const run = (minute: number, over: Partial<RunSummary> = {}): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: ++seq,
  attempt: 1,
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  actor: 'maria',
  status: 'completed',
  conclusion: 'success',
  created_at: new Date(T0 + minute * 60_000).toISOString(),
  duration_s: 60,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

const fail = (minute: number, over: Partial<RunSummary> = {}): RunSummary =>
  run(minute, { conclusion: 'failure', ...over })

const update = (minute: number, name: string, over: Partial<RunSummary> = {}): RunSummary => {
  const title = `${name} - Update #${minute}`
  return underWorkflow(fail(minute, { workflow: title, title, ...over }))
}

describe('redEpisodes', () => {
  it('closes a spell at the next success of the same workflow', () => {
    const [e] = redEpisodes([run(0), fail(10), fail(20), run(40)])
    expect(e?.endedAt).not.toBeNull()
    expect(e?.seconds).toBe((41 - 11) * 60)
  })
  it('leaves a spell open while the last settled run failed', () => {
    const episodes = redEpisodes([run(0), fail(10)])
    expect(episodes).toHaveLength(1)
    expect(episodes[0]?.endedAt).toBeNull()
    expect(episodes[0]?.seconds).toBeNull()
  })
  it('keeps each workflow and repository apart', () => {
    const runs = [fail(0, { workflow: 'lint' }), run(5, { workflow: 'ci' }), run(9, { workflow: 'lint' })]
    const episodes = redEpisodes(runs)
    expect(episodes).toHaveLength(1)
    expect(episodes[0]?.workflow).toBe('lint')
  })
  it('ignores pull request runs, cancelled runs and runs still going', () => {
    const runs = [
      fail(0, { event: 'pull_request', branch: 'x' }),
      run(2, { conclusion: 'cancelled' }),
      fail(4, { status: 'in_progress', conclusion: '' }),
    ]
    expect(redEpisodes(runs)).toEqual([])
  })
  it('counts a scheduled run as the default branch', () => {
    expect(redEpisodes([fail(0, { event: 'schedule', branch: 'x' })])).toHaveLength(1)
  })
})

describe('redNow', () => {
  it('names each red workflow once, the one that broke first at the top', () => {
    const runs = [
      fail(20, { workflow: 'lint' }),
      fail(10),
      update(30, 'pip in /.'),
      update(40, 'npm in /web'),
    ]
    expect(redNow(runs).map((e) => e.workflow)).toEqual(['ci', 'lint', 'Dependabot'])
  })

  it('follows each update of Dependabot on its own', () => {
    const passed = update(50, 'pip in /.', { conclusion: 'success' })
    expect(redNow([update(30, 'pip in /.'), passed])).toEqual([])
    expect(redNow([update(30, 'go_modules in /.'), passed])).toMatchObject([{ update: 'Go modules in /' }])
  })
})

describe('defaultHealth', () => {
  it('has no rate and no state without a settled default-branch run', () => {
    const h = defaultHealth([run(0, { event: 'pull_request', branch: 'x' })])
    expect(h).toMatchObject({ finished: 0, ratePct: null, red: null, redSince: null })
  })
  it('reports the success rate and a green state', () => {
    const h = defaultHealth([fail(0), run(10), run(20), run(30)])
    expect(h.finished).toBe(4)
    expect(h.ratePct).toBe(75)
    expect(h.red).toBe(false)
    expect(h.redSince).toBeNull()
  })
  it('reports red since the first failure of the open spell', () => {
    const h = defaultHealth([run(0), fail(10), fail(20)])
    expect(h.red).toBe(true)
    expect(h.redSince).toBe(T0 + 11 * 60_000)
    expect(h.redWorkflows).toEqual(['ci'])
  })
  it('is red while any workflow is red', () => {
    const h = defaultHealth([run(0), fail(5, { workflow: 'lint' })])
    expect(h.red).toBe(true)
    expect(h.redWorkflows).toEqual(['lint'])
  })
})

describe('timeToGreen', () => {
  it('needs two closed spells before it states a median', () => {
    const one = timeToGreen([fail(0), run(10)])
    expect(one).toMatchObject({ closed: 1, enough: false, medianS: null })
  })
  it('takes the median of the closed spells and counts the open one apart', () => {
    const runs = [fail(0), run(10), fail(20), run(50), fail(100), run(130), fail(200)]
    const t = timeToGreen(runs)
    expect(t.closed).toBe(3)
    expect(t.open).toBe(1)
    expect(t.enough).toBe(true)
    expect(t.medianS).toBe(30 * 60)
    expect(t.longestS).toBe(30 * 60)
  })
})

describe('flakyOf', () => {
  it('has no rate without a finished run', () => {
    expect(flakyOf([]).ratePct).toBeNull()
    expect(flakyOf([run(0, { status: 'in_progress', conclusion: '' })]).ratePct).toBeNull()
  })
  it('counts finished runs that passed only on a rerun', () => {
    const f = flakyOf([run(0), run(1), run(2, { attempt: 2 }), fail(3), run(4, { conclusion: 'cancelled' })])
    expect(f.finished).toBe(4)
    expect(f.flaky).toBe(1)
    expect(f.ratePct).toBe(25)
  })
  it('counts pull requests by distinct head branch', () => {
    const pr = (minute: number, branch: string, attempt: number): RunSummary =>
      run(minute, { event: 'pull_request', branch, attempt })
    const f = flakyOf([pr(0, 'a', 2), pr(1, 'a', 3), pr(2, 'b', 2), run(3, { attempt: 2 })])
    expect(f.flaky).toBe(4)
    expect(f.prsHit).toBe(2)
  })
  it('sums the minutes of every completed rerun', () => {
    const f = flakyOf([
      run(0, { attempt: 2, duration_s: 120 }),
      fail(1, { attempt: 2, duration_s: 180 }),
      run(2, { duration_s: 600 }),
    ])
    expect(f.rerunMinutes).toBe(5)
  })
  it('ranks workflows by how often they flaked and shows n', () => {
    const f = flakyOf([
      run(0, { workflow: 'e2e', attempt: 2 }),
      run(1, { workflow: 'e2e' }),
      run(2, { workflow: 'unit', attempt: 2 }),
      run(3, { workflow: 'unit', attempt: 2 }),
    ])
    expect(f.top.map((w) => [w.workflow, w.flaky, w.finished])).toEqual([
      ['unit', 2, 2],
      ['e2e', 1, 2],
    ])
  })
})

describe('wasteOf', () => {
  it('counts cancelled runs with their minutes, skipped runs and rerun minutes', () => {
    const w = wasteOf([
      run(0, { conclusion: 'cancelled', duration_s: 90 }),
      run(1, { conclusion: 'cancelled', duration_s: 30 }),
      run(2, { conclusion: 'skipped', duration_s: 0 }),
      run(3, { attempt: 2, duration_s: 300 }),
      run(4),
    ])
    expect(w).toEqual({ cancelled: 2, cancelledMinutes: 2, skipped: 1, rerunMinutes: 5 })
  })
})

describe('inFlightOf', () => {
  it('splits queued from running', () => {
    const f = inFlightOf([
      run(0, { status: 'queued', conclusion: '' }),
      run(1, { status: 'waiting', conclusion: '' }),
      run(2, { status: 'in_progress', conclusion: '' }),
      run(3),
    ])
    expect(f).toEqual({ queued: 2, running: 1 })
  })
})

describe('greenTile', () => {
  const g = { runs: 4, closed: 0, open: 0, medianS: null, enough: false, longestS: null }
  it('says that the branch was never red when there is no spell', () => {
    expect(greenTile(g)).toEqual({ words: 'Never red', sub: 'No default branch failed in this range' })
  })
  it('does not call a branch green that has no result', () => {
    expect(greenTile({ ...g, runs: 0 })).toEqual({ value: 'n/a', sub: 'No result on a default branch' })
  })
  it('says what is missing for a time', () => {
    expect(greenTile({ ...g, closed: 1, open: 1 })).toEqual({
      value: 'n/a',
      sub: 'Only 1 recovery so far, it needs 2, 1 still red',
    })
    expect(greenTile({ ...g, open: 1 })).toEqual({
      words: 'Still red',
      sub: '1 workflow did not pass again yet',
    })
  })
  it('says of how many it is the middle one once enough spells closed', () => {
    expect(greenTile({ ...g, closed: 3, enough: true, medianS: 60 })).toEqual({
      value: '1m 00s',
      sub: 'The middle one of 3 recoveries',
    })
  })
})
