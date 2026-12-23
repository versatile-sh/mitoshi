import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../app/store'
import type { TestBatch } from '../features/livetests/types'
import { isRunSummaries, isRunView } from '../model/guards'
import type { RunSummary, RunView } from '../model/types'
import { LocalRequest } from '../testing/localRequest'
import runs from '../../public/demo/runs.json'
import sample from '../../public/demo/run.json'
import { api, setTransport } from './api'
import { isReportOf, showRuns, showTests, showView, takeView } from './live'
import { createTransport } from './transport'

const reportOf = (answer: unknown): RunView => {
  if (!isRunView(answer)) throw new Error('the sample is no report of a run')
  return answer
}

const held = reportOf(sample)

const sent = (rev: number, change: (view: RunView) => void): RunView => {
  const view = structuredClone(held)
  view.rev = rev
  change(view)
  return view
}

const jobsOf = (view: RunView) => view.jobs ?? []

describe('isReportOf', () => {
  const run = { repo: 'o/a', id: 7, attempt: 1 }

  it('knows the report of the open run and nothing else of it', () => {
    const asked = ['run?repo=o%2Fa&id=7&attempt=1', 'run?attempt=1&id=7&repo=o/a']
    expect(asked.map((a) => isReportOf(run, a))).toEqual([true, true])
    const others = [
      'run/graph?repo=o%2Fa&id=7&attempt=1',
      'run?repo=o%2Fa&id=7&attempt=2',
      'run?repo=o%2Fb&id=7&attempt=1',
      'run',
    ]
    expect(others.some((a) => isReportOf(run, a))).toBe(false)
  })
})

describe('takeView', () => {
  it('keeps the jobs that did not change, so that only the others are drawn again', () => {
    const next = takeView(
      held,
      sent(held.rev + 1, (view) => {
        const [first] = jobsOf(view)
        if (first) first.name = 'renamed'
      }),
    )
    const [first, ...others] = jobsOf(next)
    expect(first?.name).toBe('renamed')
    expect(others.length).toBeGreaterThan(0)
    expect(others.every((job, i) => job === jobsOf(held)[i + 1])).toBe(true)
  })

  it('leaves the report alone when an older one arrives', () => {
    expect(
      takeView(
        held,
        sent(held.rev, () => undefined),
      ),
    ).toBe(held)
  })
})

const rowsOf = (answer: unknown): RunSummary[] => {
  if (!isRunSummaries(answer)) throw new Error('the sample is no list of runs')
  return answer.slice(0, 2)
}

const batchOf = (seq: number): TestBatch => ({
  job_id: 1,
  seq,
  t: seq,
  runner: 'go test',
  done: seq,
  total: 9,
  failed: 0,
  running: [],
  running_more: 0,
  finished: [],
  dropped: 0,
  suite: null,
})

describe('an answer that arrives after a newer event', () => {
  const run = { repo: 'o/a', id: 7, attempt: 1 }
  let arrive = new EventTarget()

  const onItsWay = (body: unknown): void => {
    const arrived = new Promise((r) => arrive.addEventListener('arrive', r, { once: true }))
    vi.stubGlobal('fetch', async () => {
      await arrived
      return new Response(JSON.stringify(body), { headers: { 'content-type': 'application/json' } })
    })
  }

  beforeEach(() => {
    arrive = new EventTarget()
    setTransport(createTransport('local'))
    vi.stubGlobal('Request', LocalRequest)
  })

  afterEach(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
  })

  it('does not take the report of the run back', async () => {
    onItsWay(held)
    const store = createStore()
    const asked = store.dispatch(api.endpoints.run.initiate(run))
    const newer = sent(held.rev + 1, (view) => (view.run.title = 'newer'))
    store.dispatch(showView(run, newer))
    arrive.dispatchEvent(new Event('arrive'))
    await asked
    const shown = api.endpoints.run.select(run)(store.getState()).data
    expect([shown?.rev, shown?.run.title]).toEqual([held.rev + 1, 'newer'])
  })

  it('stays when it is the newer one', async () => {
    onItsWay(sent(held.rev + 2, (view) => (view.run.title = 'newest')))
    const store = createStore()
    const asked = store.dispatch(api.endpoints.run.initiate(run))
    const older = sent(held.rev + 1, () => undefined)
    store.dispatch(showView(run, older))
    arrive.dispatchEvent(new Event('arrive'))
    await asked
    expect(api.endpoints.run.select(run)(store.getState()).data?.run.title).toBe('newest')
  })

  it('does not take the list of runs back', async () => {
    const [first, second] = rowsOf(runs)
    if (!first || !second) throw new Error('the sample has no two runs')
    onItsWay([first])
    const store = createStore()
    const asked = store.dispatch(api.endpoints.runs.initiate({ repo: 'o/a' }))
    store.dispatch(showRuns('o/a', [second]))
    store.dispatch(showRuns('o/a', [second, first]))
    arrive.dispatchEvent(new Event('arrive'))
    await asked
    const shown = (): number[] | undefined =>
      api.endpoints.runs
        .select({ repo: 'o/a' })(store.getState())
        .data?.map((r) => r.id)
    await vi.waitFor(() => expect(shown()).toEqual([second.id, first.id]))
  })

  it('does not take the tests of the run back', async () => {
    onItsWay({ run_attempt: 1, jobs: [batchOf(3)] })
    const store = createStore()
    const asked = store.dispatch(api.endpoints.runTests.initiate(run))
    store.dispatch(showTests(run, [{ batch: batchOf(4), of: 1, now: 1 }]))
    store.dispatch(showTests(run, [{ batch: batchOf(5), of: 1, now: 2 }]))
    arrive.dispatchEvent(new Event('arrive'))
    await asked
    const shown = (): number[] | undefined =>
      api.endpoints.runTests
        .select(run)(store.getState())
        .data?.jobs.map((j) => j.done)
    await vi.waitFor(() => expect(shown()).toEqual([5]))
  })
})
