import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { JobView } from '../../model/types'
import { job } from '../run/testViews'
import { NoLog } from './NoLog'

const started = '2026-12-22T19:49:44Z'

const said = (over: Partial<JobView>, error?: unknown): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <NoLog job={job(over)} error={error} onSteps={() => {}} />
    </Provider>,
  )

const missing = { status: 404, data: { code: 'not_found', title: 'Not found' } }
const early = { status: 409, data: { code: 'not_ready', title: 'Not ready' } }

describe('NoLog', () => {
  it('says that a skipped job has no log and offers no steps', () => {
    const html = said({ conclusion: 'skipped' })
    expect(html).toContain('This job was skipped')
    expect(html).not.toContain('See the steps')
  })

  it('says of a job cancelled while it ran that it left no log, not that a log was deleted', () => {
    const html = said({ conclusion: 'cancelled', started_at: '2026-12-18T10:00:00Z' })
    expect(html).toContain('This job left no log')
    expect(html).not.toContain('deletes')
  })

  it('says that a job cancelled in the queue never started', () => {
    expect(said({ conclusion: 'cancelled' })).toContain('This job never started')
  })

  it('says when the log of a running job comes and shows the way to its steps', () => {
    const html = said({ status: 'in_progress', started_at: started }, early)
    expect(html).toContain('The log comes when the job ends')
    expect(html).toContain('See the steps')
  })

  it('says that the log of an old job is gone instead of showing an error', () => {
    const html = said({ conclusion: 'success', started_at: started }, missing)
    expect(html).toContain('The log of this job is gone')
    expect(html).not.toContain('role="alert"')
  })

  it('shows any other error as an error', () => {
    const html = said({ conclusion: 'success', started_at: started }, { status: 500, data: null })
    expect(html).not.toContain('The log of this job is gone')
  })
})
