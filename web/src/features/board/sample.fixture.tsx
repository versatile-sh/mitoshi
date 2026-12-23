import type { ThunkAction, UnknownAction } from '@reduxjs/toolkit'
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { vi } from 'vite-plus/test'
import { api, setTransport } from '../../api/api'
import { createTransport, demoRepos } from '../../api/transport'
import { place } from '../../app/address'
import { openBrowser } from '../../app/address.fixture'
import { ConfigProvider } from '../../app/config'
import { ShownPlaceProvider } from '../../app/route'
import { createStore, type RootState } from '../../app/store'

const HOST = 'https://ci.example'
const FILES = join(import.meta.dirname, '../../../public')
const ROUNDS = 8

type Store = ReturnType<typeof createStore>
type Asked = ThunkAction<PromiseLike<unknown>, RootState, unknown, UnknownAction>
type Endpoint = { initiate: (arg: unknown) => Asked }

const isEndpoint = (v: unknown): v is Endpoint => typeof v === 'object' && v !== null && 'initiate' in v

const answer = async ({ url }: Request): Promise<Response> => {
  const text = await readFile(join(FILES, decodeURIComponent(new URL(url).pathname)), 'utf8').catch(
    () => null,
  )
  return text === null
    ? Response.json({ detail: 'There is no such sample.' }, { status: 404 })
    : new Response(text, { headers: { 'content-type': 'application/json' } })
}

const heard = (store: Store, open: Set<string>): Store => ({
  ...store,
  getState: () => {
    const state = store.getState()
    const queries = new Proxy(state.api.queries, {
      get: (all, key) => {
        if (typeof key === 'string' && !(key in all)) open.add(key)
        return Reflect.get(all, key)
      },
    })
    return { ...state, api: { ...state.api, queries } }
  },
})

const ask = async (store: Store, question: string): Promise<void> => {
  const [, name = '', arg = ''] = /^(\w+)\((.*)\)$/s.exec(question) ?? []
  const endpoint: unknown = Reflect.get(api.endpoints, name)
  if (isEndpoint(endpoint))
    await store.dispatch(endpoint.initiate(arg === 'undefined' ? undefined : JSON.parse(arg)))
}

/** Draws parts of a page from the sample data without a browser: what they ask for is read from its files, and they are drawn again until they ask for nothing new. `vi.unstubAllGlobals` and the transport of before put everything back. */
export const openSample = (address: string) => {
  openBrowser(address)
  const demo = createTransport('demo')
  setTransport({ ...demo, url: (route) => `${HOST}${demo.url(route)}` })
  vi.stubGlobal('fetch', answer)
  const store = createStore()
  const drawn = (page: ReactNode, open: Set<string>): string =>
    renderToStaticMarkup(
      <Provider store={heard(store, open)}>
        <ConfigProvider value={{ mode: 'demo', repos: demoRepos }}>
          <ShownPlaceProvider value={place()}>{page}</ShownPlaceProvider>
        </ConfigProvider>
      </Provider>,
    )
  const draw = async (page: ReactNode, left = ROUNDS): Promise<string> => {
    const open = new Set<string>()
    const html = drawn(page, open)
    if (open.size === 0) return html
    if (left === 0) throw new Error('The page asks for something new each time it is drawn.')
    await Promise.all([...open].map((question) => ask(store, question)))
    return draw(page, left - 1)
  }
  return draw
}
