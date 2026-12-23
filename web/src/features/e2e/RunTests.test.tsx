import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import rerun from '../../../public/demo/run/e2e-rerun.json'
import { createStore } from '../../app/store'
import { readReport } from './read'
import { RunTests } from './RunTests'
import { e2eRun, e2eTest, totals } from './testData'
import type { E2EReport, Totals } from './types'

const answer = vi.hoisted(() => ({ report: undefined as unknown }))

vi.mock('./e2eApi', async (original) => ({
  ...(await original<typeof import('./e2eApi')>()),
  useE2EReport: () => ({ currentData: answer.report, reading: false, isError: false }),
}))

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/',
}))

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const run = { repo: 'o/r', id: 9, attempt: 2 }

const draw = (over: Partial<E2EReport>): string => {
  answer.report = {
    repo: 'o/r',
    run_id: 9,
    run_attempt: 2,
    runs: [],
    coverage: [],
    base_branch: 'main',
    can_read_detail: true,
    ...over,
  }
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <RunTests
        run={run}
        state={{ status: 'completed', conclusion: 'success', attempt: run.attempt }}
        route={{ name: 'run', ...run, tab: 'tests' }}
        jobs={[]}
      />
    </Provider>,
  )
}

describe('the notes over the tests of a run', () => {
  const tests = [e2eTest({ id: 'a', from_attempt: 1 }), e2eTest({ id: 'b' })]
  const carried = [{ from_attempt: 1, shards: [1], specs: 1, tests: 1 }]
  const line = '1 of 2 tests is from attempt 1 of this run, with all of shard 1.'

  it('tell what is from an earlier attempt, which is no warning', () => {
    const out = draw({ runs: [e2eRun({ tests, carried, totals: totals({ tests: 2, passed: 2 }) })] })
    expect(out).toContain(line)
    expect(out).not.toContain('note tone-warn')
  })

  it('say it of a real rerun, whose earlier results are marked in the list', () => {
    const out = draw(readReport(rerun))
    expect(out).toContain('3 of 4 tests are from attempt 1 of this run, with all of shard 1.')
    expect(out).toMatch(/e2e-row-spec.*From attempt 1</s)
    expect(out).not.toContain('note tone-warn')
  })

  it('are absent when nothing is', () => {
    expect(draw({ runs: [e2eRun({ tests, totals: totals({ tests: 2, passed: 2 }) })] })).not.toContain(
      'class="note',
    )
  })
})

const said = (over: Partial<Totals>): string => draw({ runs: [e2eRun({ totals: totals(over) })] })

describe('the figure of the passed tests', () => {
  it('says 100% only when every test passed', () => {
    expect(said({ tests: 844, passed: 842, failed: 1, flaky: 1 })).toContain('of 844 tests, 99%')
    expect(said({ tests: 844, passed: 844 })).toContain('of 844 tests, 100%')
  })
})
