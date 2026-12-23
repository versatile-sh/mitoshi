import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { drawn, placeholder, readAhead, serveSamples, stopSamples } from '../../testing/samples'
import { RunArtifacts } from './Artifacts'
import { runTabs } from './tabsAhead'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '?demo',
}))

const run = { repo: 'versatile-sh/vtc', id: 50322554217, attempt: 0 }

beforeAll(serveSamples)

afterAll(stopSamples)

describe('a tab of a run', () => {
  it('opens with its answer: artifacts', async () => {
    expect(drawn(<RunArtifacts run={run} />, '')).toMatch(placeholder)
    const store = await readAhead(runTabs(run, 'github'), ['artifacts'])
    expect(drawn(<RunArtifacts run={run} />, '', store)).not.toMatch(placeholder)
  })

  it('costs GitHub nothing before somebody is about to open it', () => {
    expect(runTabs(run, 'github')(createStore().getState()).map((a) => a.tab)).toEqual(['artifacts'])
  })

  it('asks for no artifacts of a run that has none on GitHub', () => {
    expect(runTabs(run, 'local')(createStore().getState())).toEqual([])
    expect(runTabs(run, undefined)(createStore().getState())).toEqual([])
  })
})
