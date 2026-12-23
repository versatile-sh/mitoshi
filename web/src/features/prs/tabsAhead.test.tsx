import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import pull from '../../../public/demo/pr/709.json'
import { createStore, type AppStore } from '../../app/store'
import { drawn, placeholder, readAhead, serveSamples, stopSamples } from '../../testing/samples'
import { PrFiles } from './PrFiles'
import { PrPipeline } from './PrPipeline'
import { prTabs } from './tabsAhead'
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
  store = await readAhead(prTabs(pr), ['pipeline', 'files'])
}, 30_000)

afterAll(stopSamples)

describe('a tab of a pull request', () => {
  it('opens with its answer: files', () => {
    expect(drawn(<PrFiles pr={pr} />, `${at}?tab=files`)).toMatch(placeholder)
    expect(drawn(<PrFiles pr={pr} />, `${at}?tab=files`, store)).not.toMatch(placeholder)
  })

  it('opens with its answer: pipeline, with the jobs of the run it picks', () => {
    expect(drawn(pipeline, `${at}?tab=pipeline`)).toMatch(placeholder)
    expect(drawn(pipeline, `${at}?tab=pipeline`, store)).not.toMatch(placeholder)
  })

  it('costs GitHub nothing before somebody is about to open it', () => {
    for (const state of [createStore().getState(), store.getState()])
      expect(prTabs(pr)(state).filter((a) => a.tab === null)).toEqual([])
  })

  it('knows the graph of that run, so that its jobs do not move once they are drawn', () => {
    const needed = prTabs(pr)(store.getState())
    expect(needed).toHaveLength(4)
    expect(needed.at(-1)?.answer(store.getState()).data).toHaveProperty('nodes')
  })
})
