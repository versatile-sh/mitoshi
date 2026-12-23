import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ShownPlaceProvider } from '../../app/route'
import { createStore } from '../../app/store'
import { Pipeline } from './Pipeline'
import type { RunRoute } from './tabs'
import { job, view } from './testViews'

vi.stubGlobal('location', { pathname: '/run/o/r/1/2', search: '' })

const ran = { started_at: '2026-08-16T10:00:00Z', completed_at: '2026-08-16T10:01:13Z' }

const again = view(
  [
    job({ id: 1, name: 'build', conclusion: 'success', ...ran, kept: true }),
    job({ id: 2, name: 'check', conclusion: 'failure', ...ran }),
  ],
  'completed',
)

const quiet = () => undefined

const opened = (id?: number): string => {
  const route: RunRoute = {
    name: 'run',
    repo: 'o/r',
    id: 1,
    attempt: 2,
    tab: 'canvas',
    ...(id === undefined ? {} : { job: id }),
  }
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <ShownPlaceProvider value="/run/o/r/1/2?tab=canvas">
        <Pipeline
          view={{ ...again, run: { ...again.run, attempt: 2 } }}
          mode="demo"
          route={route}
          onRoute={quiet}
          withQueue
          onQueue={quiet}
        />
      </ShownPlaceProvider>
    </Provider>,
  )
}

describe('the job that is open beside the pipeline', () => {
  it('is the one the address names', () => {
    expect(opened()).not.toContain('id="job-detail"')
    expect(opened(2)).toContain('id="job-detail"')
    expect(opened(2)).not.toContain('Not run again')
  })

  it('may be one that this attempt did not run again, and says so', () => {
    expect(opened(1)).toContain('Not run again: this is its result from')
  })
})
