import { describe, expect, it } from 'vite-plus/test'
import { prSummary } from '../prs/testData'
import { followOf, knownIn } from './known'
import { run } from './testData'

const listed = (over: Parameters<typeof run>[0]) => ({
  ...run(over),
  duration_s: 1,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

const view = (id: number, attempt: number) => ({
  run: run({ id, attempt }),
  jobs: null,
  shards: null,
  analysis: { totals: { wall_s: 1, runner_s: 1, queue_s: 0 } },
  elapsed_s: 1,
  eta_s: 0,
  has_samples: false,
  rev: 1,
  at: '2026-12-18T15:06:04Z',
})

const answers = (...all: [endpointName: string, data: unknown, originalArgs?: unknown][]) =>
  Object.fromEntries(
    all.map(([endpointName, data, originalArgs], i) => [String(i), { endpointName, data, originalArgs }]),
  )

describe('what the app has read', () => {
  it('has every run once, in its newest attempt, the newest run first', () => {
    const { runs } = knownIn(
      answers(
        ['runs', [listed({ id: 1, attempt: 1 }), listed({ id: 2, created_at: '2026-12-19T00:00:00Z' })]],
        ['fleet', { runs: [listed({ id: 1, attempt: 2, status: 'in_progress' })], unreachable: [] }],
        ['overview', { repos: [{ repo: 'acme/web', health: 'ok', last_run: listed({ id: 3 }) }] }],
        ['prRuns', { commits: [{ runs: [listed({ id: 1, attempt: 2 })] }] }],
        ['runsPage', { runs: [listed({ id: 4, created_at: '2026-12-20T00:00:00Z' })], total: 1 }],
      ),
    )
    expect(runs.map((r) => [r.id, r.attempt, r.status])).toEqual([
      [4, 1, 'completed'],
      [2, 1, 'completed'],
      [1, 2, 'completed'],
      [3, 1, 'completed'],
    ])
  })

  it('has the paths that a pull request changes under its number', () => {
    const data = { head_sha: 'a', files: [{ filename: 'go.mod' }, { filename: 7 }], truncated: false }
    const { files } = knownIn(answers(['prFiles', data, { repo: 'acme/web', number: 4, head: 'a' }]))
    expect([...files]).toEqual([['acme/web#4', ['go.mod']]])
  })

  it('has the pages of runs, the pull requests and the health of the repositories', () => {
    const known = knownIn(
      answers(
        ['run', view(7, 1)],
        ['prs', [prSummary({ number: 4, title: 'old', updated_at: '2026-12-01T00:00:00Z' })]],
        ['openPrs', { prs: [prSummary({ number: 4, title: 'new', updated_at: '2026-12-02T00:00:00Z' })] }],
        ['overview', { repos: [{ repo: 'acme/web', health: 'failing' }] }],
      ),
    )
    expect(known.views.map((v) => v.run.id)).toEqual([7])
    expect(known.runs.map((r) => r.id)).toEqual([7])
    expect(known.prs.map((p) => p.title)).toEqual(['new'])
    expect(known.health.get('acme/web')).toBe('failing')
  })

  it('tells a run that nobody follows from one that was not asked about', () => {
    const at = { repo: 'acme/web', id: 7 }
    expect(followOf(knownIn({}), at)).toBeUndefined()
    expect(followOf(knownIn(answers(['follows', { follows: [] }])), at)).toBeNull()
    const follows = [{ ...at, sinks: [] }]
    expect(followOf(knownIn(answers(['follows', { follows }])), at)).toMatchObject(at)
  })

  it('passes over an answer of another shape', () => {
    const odd = answers(['runs', null], ['fleet', 'no'], ['prs', [{ number: 1 }]], ['run', {}])
    expect(knownIn(odd)).toEqual(knownIn({}))
  })
})
