import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import pull from '../../../public/demo/pr/709.json'
import { createStore, type AppStore } from '../../app/store'
import { drawn, freeOf, placeholder, readAhead, serveSamples, stopSamples } from '../../testing/samples'
import { PrFiles } from './PrFiles'
import { PrPipeline } from './PrPipeline'
import { prFirst, prTabs } from './tabsAhead'
import type { PrSummary } from './types'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '?demo',
}))

const pr: PrSummary = { ...pull.pr, state: 'open', checks: { ...pull.pr.checks, state: 'failure' } }
const at = `/pr/${pr.repo}/${pr.number}`
const pipeline = (
  <PrPipeline
    pr={pr}
    context={undefined}
    route={{ name: 'pr', repo: pr.repo, number: pr.number, tab: 'pipeline' }}
    now={0}
  />
)

let store: AppStore

beforeAll(async () => {
  serveSamples()
  store = await readAhead(prTabs(pr))
}, 30_000)

afterAll(stopSamples)

const filesAt = (asked?: string): string =>
  drawn(<PrFiles pr={pr} asked={asked} />, `${at}?tab=files`, store)

describe('a tab of a pull request', () => {
  it('opens with its answer: files', () => {
    expect(drawn(<PrFiles pr={pr} />, `${at}?tab=files`)).toMatch(placeholder)
    expect(drawn(<PrFiles pr={pr} />, `${at}?tab=files`, store)).not.toMatch(placeholder)
  })

  it('opens the file its address names, also one that starts closed, and marks it in the tree', () => {
    const name = 'testdata/timings.json'
    const opens = (html: string) => html.split(`data-file="${name}"`)[1]?.match(/aria-expanded="(\w+)"/)?.[1]
    expect(opens(filesAt())).toBe('false')
    expect(opens(filesAt(name))).toBe('true')
    expect(filesAt(name)).toContain(`aria-selected="true" aria-label="${name},`)
    expect(filesAt('gone.ts')).toContain('aria-selected="true"')
  })

  it('opens with its answer: pipeline, with the jobs of the run it picks', () => {
    expect(drawn(pipeline, `${at}?tab=pipeline`)).toMatch(placeholder)
    expect(drawn(pipeline, `${at}?tab=pipeline`, store)).not.toMatch(placeholder)
  })

  it('is never asked for without a look at what the server has at hand', () => {
    for (const known of [createStore(), store]) expect(freeOf(prTabs(pr), known)).toEqual([])
  })

  it('knows the graph and the caches of that run, so that its pipeline is drawn once', () => {
    const state = store.getState()
    const answers = prTabs(pr)(state).map((a) => a.answer(state).data)
    expect(answers).toHaveLength(5)
    expect(answers.at(-2)).toHaveProperty('nodes')
    expect(answers.at(-1)).toHaveProperty('jobs')
  })
})

describe('a pull request that somebody points at in a list', () => {
  it('is read as far as its overview and its pipeline, without the logs of each job', () => {
    const wanted = prFirst(pr)(store.getState()).filter((a) => !a.costly)
    expect(wanted.map((a) => a.id.split(' ')[0])).toEqual(['pr', 'prContext', 'prRuns', 'run', 'runGraph'])
  })
})
