import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { vi } from 'vite-plus/test'
import config from '../../public/demo/config.json'
import { keepAhead, type Needed } from '../api/ahead'
import { setTransport } from '../api/api'
import { createTransport } from '../api/transport'
import { ConfigProvider } from '../app/config'
import { ShownHashProvider } from '../app/route'
import { createStore, type AppStore } from '../app/store'

const files = import.meta.glob<unknown>('../../public/demo/**/*.json', { import: 'default' })

/** Answers what a page asks for from the files of the demo. */
export const serveSamples = (): void => {
  const demo = createTransport('demo')
  setTransport({ ...demo, url: (asked) => `http://127.0.0.1/${demo.url(asked)}` })
  vi.stubGlobal('location', { hash: '', search: '?demo', pathname: '/' })
  vi.stubGlobal('fetch', async ({ url }: Request) => {
    const load = files[`../../public${new URL(url).pathname}`]
    return load ? Response.json(await load()) : Response.json({ title: 'Not Found' }, { status: 404 })
  })
}

/** Undoes what `serveSamples` did. */
export const stopSamples = (): void => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
}

/** A store after what is `needed` was read ahead: what the server has by itself, and what the `tabs` that somebody is about to open show. */
export const readAhead = async (needed: Needed, tabs: readonly string[]): Promise<AppStore> => {
  const { window, document } = globalThis
  vi.stubGlobal('window', { requestIdleCallback: (run: () => void) => setTimeout(run) })
  vi.stubGlobal('document', { hidden: false, addEventListener: () => {}, removeEventListener: () => {} })
  const store = createStore()
  const { aim, leave } = keepAhead(store, needed)
  aim(tabs, true)
  await vi.waitFor(
    () => {
      const state = store.getState()
      const meant = needed(state).filter((a) => a.tab === null || tabs.includes(a.tab))
      if (meant.some((a) => a.answer(state).data === undefined)) throw new Error('still reading')
    },
    { timeout: 20_000 },
  )
  leave()
  vi.stubGlobal('window', window)
  vi.stubGlobal('document', document)
  return store
}

/** The names of the queries that were asked in `store`. */
export const askedIn = (store: AppStore): string[] =>
  Object.values(store.getState().api.queries).flatMap((q) => q?.endpointName ?? [])

/** What stands in for an answer that is on its way. */
export const placeholder = /class="[^"]*skeleton|aria-busy="true"/

/** What a part of the page at `hash` draws first with what `store` holds. */
export const drawn = (part: ReactNode, hash: string, store: AppStore = createStore()): string =>
  renderToStaticMarkup(
    <Provider store={store}>
      <ConfigProvider value={{ ...config, mode: 'demo' }}>
        <ShownHashProvider value={hash}>{part}</ShownHashProvider>
      </ConfigProvider>
    </Provider>,
  )
