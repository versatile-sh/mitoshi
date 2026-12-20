import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import type { AppConfig } from '../../model/types'
import { RunStale } from './RunStale'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

const render = (config: AppConfig, running: boolean): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={config}>
        <RunStale running={running} />
      </ConfigProvider>
    </Provider>,
  )

describe('RunStale', () => {
  it('tells a running run on an on-demand server to refresh', () => {
    const out = render({ mode: 'local', repos: [], sync: 'on-demand' }, true)
    expect(out).toContain('Running, refresh to update')
    expect(out).toContain('Refresh</span>')
  })

  it('stays silent for a finished run, a background server and a team server', () => {
    expect(render({ mode: 'local', repos: [], sync: 'on-demand' }, false)).toBe('')
    expect(render({ mode: 'local', repos: [], sync: 'background' }, true)).toBe('')
    expect(render({ mode: 'server', repos: [] }, true)).toBe('')
  })
})
