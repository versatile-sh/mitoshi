import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { vi } from 'vite-plus/test'
import config from '../../public/demo/config.json'
import { keepAhead, type Ahead, type Needed } from '../api/ahead'
import { currentTransport, setTransport } from '../api/api'
import { createTransport } from '../api/transport'
import { ConfigProvider } from '../app/config'
import { ShownPlaceProvider } from '../app/route'
import { createStore, type AppStore } from '../app/store'

const files = import.meta.glob<unknown>('../../public/demo/**/*.json', { import: 'default' })

/** Answers what a page asks for from the files of the demo. */
export const serveSamples = (): void => {
  const demo = createTransport('demo')
  setTransport({ ...demo, url: (asked) => `http://127.0.0.1${demo.url(asked)}` })
  vi.stubGlobal('location', { pathname: '/', search: '?demo' })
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

/** A store after all that is `needed` was read ahead from a server that has at hand what the demo has; nobody was about to open a tab. */
export const readAhead = async (needed: Needed): Promise<AppStore> => {
  const { window, document } = globalThis
  const demo = currentTransport()
  setTransport({ ...demo, mode: 'server' })
  vi.stubGlobal('window', { requestIdleCallback: (run: () => void) => setTimeout(run) })
  vi.stubGlobal('document', { hidden: false, addEventListener: () => {}, removeEventListener: () => {} })
  const store = createStore()
  const from = new Map<string, number>()
  const { leave } = keepAhead(store, needed, { from })
  const isLeft = (a: Ahead): boolean => {
    const { data, isUninitialized } = a.answer(store.getState())
    return data === undefined && !(isUninitialized && from.has(a.id))
  }
  await vi.waitFor(
    () => {
      if (needed(store.getState()).some(isLeft)) throw new Error('still reading')
    },
    { timeout: 20_000 },
  )
  leave()
  setTransport(demo)
  vi.stubGlobal('window', window)
  vi.stubGlobal('document', document)
  return store
}

/** The names of the queries that cost GitHub nothing, whoever has read before. */
export const freeOf = (needed: Needed, store: AppStore): string[] =>
  needed(store.getState()).flatMap((a) => (a.tab === null ? (a.id.split(' ')[0] ?? []) : []))

/** What stands in for an answer that is on its way. */
export const placeholder = /class="[^"]*skeleton|aria-busy="true"/

/** What a part of the page at the place `at` draws first with what `store` holds. */
export const drawn = (part: ReactNode, at: string, store: AppStore = createStore()): string =>
  renderToStaticMarkup(
    <Provider store={store}>
      <ConfigProvider value={{ ...config, mode: 'demo' }}>
        <ShownPlaceProvider value={at}>{part}</ShownPlaceProvider>
      </ConfigProvider>
    </Provider>,
  )
