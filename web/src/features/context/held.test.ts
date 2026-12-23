import { describe, expect, it } from 'vite-plus/test'
import { api } from '../../api/api'
import { href, runHref } from '../../app/route'
import { createStore, type AppDispatch } from '../../app/store'
import { e2eApi } from '../e2e/e2eApi'
import { readTestDetail } from '../e2e/read'
import { fleetListsApi } from '../fleet/api'
import { readRunsPage } from '../fleet/runsPage'
import { aFollow, aJob, aStep, aSummary, aTest, aView, key } from './context.fixture'
import { actionsOff, heldFor, screenOf, type Held, type Queries } from './held'
import { thingAt } from './target'

const heldAt = async (address: string, fill: (dispatch: AppDispatch) => unknown): Promise<Held> => {
  const store = createStore()
  await fill(store.dispatch)
  const thing = thingAt(address)
  if (!thing) throw new Error(`nothing at ${address}`)
  return heldFor(store.getState().api.queries, thing)
}

const list = (dispatch: AppDispatch, repo: string, runs: ReturnType<typeof aSummary>[]) =>
  dispatch(api.util.upsertQueryData('runs', { repo }, runs))

const readTheTest = (dispatch: AppDispatch) =>
  dispatch(e2eApi.util.upsertQueryData('e2eTest', { ...key, test: 'abc' }, readTestDetail({ test: aTest })))

describe('heldFor', () => {
  it('finds a run in a list that is on screen', async () => {
    const held = await heldAt(runHref(key), (dispatch) =>
      list(dispatch, 'acme/web', [aSummary({ id: 41 }), aSummary({ branch: 'main' })]),
    )
    expect(held.run).toMatchObject({ id: 42, branch: 'main' })
    expect(held.view).toBeUndefined()
  })

  it('finds a run in the list over every repository', async () => {
    const vars = { repo: [], workflow: [], branch: [], event: [], actor: [], ref: [] }
    const asked = { org: 'acme', followed: 1000, vars, status: 'all', search: '', limit: 100 } as const
    const held = await heldAt(runHref(key), (dispatch) =>
      dispatch(
        fleetListsApi.util.upsertQueryData('runsPage', asked, readRunsPage({ runs: [aSummary()], total: 1 })),
      ),
    )
    expect(held.run).toMatchObject({ id: 42, repo: 'acme/web' })
  })

  it('prefers the open run, which knows the file of its workflow and its jobs', async () => {
    const step = aStep(3, 'Unit tests')
    const held = await heldAt(
      runHref(key, { tab: 'jobs', job: 7, step: 3, pane: 'logs' }),
      async (dispatch) => {
        await list(dispatch, 'acme/web', [aSummary()])
        await dispatch(
          api.util.upsertQueryData('run', key, aView([aJob(6), aJob(7, { step_views: [step] })])),
        )
      },
    )
    expect(held.run?.workflow_path).toBe('.github/workflows/ci.yml')
    expect(held.job?.id).toBe(7)
    expect(held.step).toEqual(step)
  })

  it('knows the run of a job from a list, where nobody has opened that run', async () => {
    const held = await heldAt(runHref(key, { tab: 'jobs', job: 7 }), (dispatch) =>
      list(dispatch, 'acme/web', [aSummary({ id: 41 }), aSummary({ conclusion: 'success' })]),
    )
    expect(held.run).toMatchObject({ id: 42, conclusion: 'success' })
    expect(held.job).toBeUndefined()
  })

  it('takes the newest attempt for an address that names none', async () => {
    const held = await heldAt(runHref({ ...key, attempt: 0 }), (dispatch) =>
      list(dispatch, 'acme/web', [aSummary({ attempt: 3 })]),
    )
    expect(held.run?.attempt).toBe(3)
  })

  it('never takes a run of another repository or another attempt', async () => {
    const other = await heldAt(runHref(key), (dispatch) =>
      list(dispatch, 'acme/api', [aSummary({ repo: 'acme/api' }), aSummary({ attempt: 2 })]),
    )
    expect(other).toEqual({})
  })

  it('reads from any run of a repository which GitHub it is on', async () => {
    const url = 'https://git.example.com/acme/web/actions/runs/1'
    const held = await heldAt(href({ name: 'repo', repo: 'acme/web', tab: 'overview' }), (dispatch) =>
      list(dispatch, 'acme/web', [aSummary({ url })]),
    )
    expect(held.origin?.url).toBe(url)
  })

  it('finds a test in the results of its run', async () => {
    const held = await heldAt(runHref(key, { tab: 'tests', tests: { test: 'abc' } }), readTheTest)
    expect(held.test).toMatchObject({ id: 'abc', spec: aTest.spec, title_path: aTest.title_path })
  })

  it('never takes the test of another repository for one with the same id', async () => {
    const held = await heldAt(href({ name: 'e2e', repo: 'acme/api', test: 'abc' }), readTheTest)
    expect(held.test).toBeUndefined()
  })

  it('knows nothing of a page', async () => {
    expect(
      await heldAt(href({ name: 'runs' }), (dispatch) => list(dispatch, 'acme/web', [aSummary()])),
    ).toEqual({})
  })
})

const following = (...follows: ReturnType<typeof aFollow>[]): Queries => ({
  follows: { endpointName: 'follows', data: { limit: 20, sinks: [], follows } },
})

const viewed = (attempt: number, view: ReturnType<typeof aView>): Queries => ({
  [`run ${attempt}`]: { endpointName: 'run', originalArgs: { ...key, attempt }, data: view },
})

const listed = (...runs: ReturnType<typeof aSummary>[]): Queries => ({
  runs: { endpointName: 'runs', originalArgs: { repo: 'acme/web' }, data: runs },
})

const runAt = (queries: Queries, attempt: number): Held => {
  const thing = thingAt(runHref({ ...key, attempt }))
  if (!thing) throw new Error('no run')
  return heldFor(queries, thing)
}

describe('a run somebody follows', () => {
  it('is known from what is said of it in the sidebar', () => {
    const held = runAt(following(aFollow({ attempt: 3 })), 0)
    expect(held.run).toMatchObject({ attempt: 3, workflow: 'ci', branch: 'fix/cart', status: 'in_progress' })
    expect(held.follow?.id).toBe(42)
  })

  it('is told apart from a run nobody follows, and from a server that has not said', () => {
    expect(runAt({ ...following(aFollow({ id: 7 })), ...listed(aSummary()) }, 1).follow).toBeNull()
    expect(runAt(listed(aSummary()), 1).follow).toBeUndefined()
  })

  it('takes its newest attempt before one that was read earlier', () => {
    const held = runAt({ ...viewed(1, aView()), ...following(aFollow({ attempt: 2 })) }, 0)
    expect(held.run).toMatchObject({ attempt: 2, status: 'in_progress' })
    expect(held.view).toBeUndefined()
    expect(held.origin?.url).toBe('https://github.com/acme/web/actions/runs/42')
  })

  it('is over as soon as one answer saw it end', () => {
    const over = aView([], { status: 'completed', conclusion: 'success' })
    expect(runAt({ ...viewed(1, over), ...following(aFollow()) }, 1).run?.status).toBe('completed')
    const ended = aFollow({ status: 'completed', conclusion: 'failure' })
    const going = aView([], { status: 'in_progress' })
    expect(runAt({ ...viewed(1, going), ...following(ended) }, 1).run?.conclusion).toBe('failure')
  })

  it('reads from another run of the repository which GitHub it is on', () => {
    const url = 'https://git.example.com/acme/web/actions/runs/1'
    const held = runAt({ ...following(aFollow()), ...listed(aSummary({ id: 1, url })) }, 0)
    expect(held.origin?.url).toBe(url)
  })
})

const screen = (here: string, attempt: number, queries: Queries = {}) => {
  const job = thingAt(runHref({ ...key, attempt }, { tab: 'jobs', job: 7 }))
  return job && screenOf(queries, here, job)
}

describe('screenOf', () => {
  it('is the page of the run a job belongs to', () => {
    expect(screen(runHref(key, { tab: 'canvas' }), 1)).toMatchObject({ tab: 'canvas', attempt: 1 })
  })

  it('knows which attempt a page of the latest one shows', () => {
    const queries = viewed(0, aView([], { attempt: 2 }))
    const here = runHref({ ...key, attempt: 0 }, { tab: 'canvas' })
    expect(screen(here, 2, queries)).toMatchObject({ tab: 'canvas', attempt: 0 })
    expect(screen(here, 1, queries)).toBeNull()
  })

  it('is no page for the job of another run', () => {
    expect(screen(runHref({ ...key, id: 43 }), 1)).toBeNull()
    expect(screen(href({ name: 'runs' }), 1)).toBeNull()
  })
})

const asked = (repo: string, enabled: boolean) => ({
  endpointName: 'githubActions',
  originalArgs: { repo },
  data: { enabled, allowed: enabled },
})

describe('actionsOff', () => {
  it('takes the answer about one repository for the whole server', () => {
    expect(actionsOff({ a: asked('acme/web', false) })).toMatchObject({ enabled: false })
  })

  it('knows nothing while they are on or nobody asked', () => {
    expect(actionsOff({ a: asked('acme/web', true) })).toBeUndefined()
    expect(actionsOff({})).toBeUndefined()
  })
})
