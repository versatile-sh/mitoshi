import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { extensionsApi } from './api'
import { extension, extensionsDoc } from './testData'
import type { ExtensionState } from './types'

class LocalRequest extends Request {
  public constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(input instanceof Request ? input : new URL(input, 'http://127.0.0.1/'), init)
  }
}

const chat = (state: ExtensionState) => extension({ name: 'google-chat', state })

const search = (state: ExtensionState) => extension({ name: 'log-search', state })

let answer: (r: Response) => void = () => undefined

const opened = async () => {
  const store = createStore()
  await store.dispatch(
    extensionsApi.util.upsertQueryData('extensions', undefined, extensionsDoc(chat('broken'), search('ok'))),
  )
  const states = () =>
    extensionsApi.endpoints.extensions
      .select()(store.getState())
      .data?.extensions.map((x) => x.state)
  const flip = (name: string, enabled: boolean) =>
    store.dispatch(extensionsApi.endpoints.switchExtension.initiate({ name, enabled }))
  return { states, flip }
}

beforeEach(() => {
  answer = () => undefined
  setTransport(createTransport('local'))
  vi.stubGlobal('location', { pathname: '/', search: '' })
  vi.stubGlobal('Request', LocalRequest)
  vi.stubGlobal('fetch', () => new Promise<Response>((r) => (answer = r)))
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

describe('the switch of an extension', () => {
  it('shows what was asked before the server answers, then what the server says', async () => {
    const { states, flip } = await opened()
    const done = flip('google-chat', false)
    expect(states()).toEqual(['off', 'ok'])
    await vi.waitFor(() => expect(answer.length).toBe(1))
    answer(Response.json(extensionsDoc(chat('off'), search('broken'))))
    await done
    await vi.waitFor(() => expect(states()).toEqual(['off', 'broken']))
  })

  it('goes back when the server refuses', async () => {
    const { states, flip } = await opened()
    const done = flip('log-search', false)
    expect(states()).toEqual(['broken', 'off'])
    await vi.waitFor(() => expect(answer.length).toBe(1))
    answer(Response.json({ title: 'Refused' }, { status: 409 }))
    await done
    expect(states()).toEqual(['broken', 'ok'])
  })
})
