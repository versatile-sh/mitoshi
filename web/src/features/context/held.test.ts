import { describe, expect, it } from 'vite-plus/test'
import { api } from '../../api/api'
import { href, runHref } from '../../app/route'
import { createStore, type AppDispatch } from '../../app/store'
import { e2eApi } from '../e2e/e2eApi'
import { readTestDetail } from '../e2e/read'
import { aJob, aStep, aSummary, aTest, aView, key } from './context.fixture'
import { actionsOff, heldFor, type Held } from './held'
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
