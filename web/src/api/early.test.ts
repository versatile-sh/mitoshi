import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore, type AppStore } from '../app/store'
import { readAs } from '../lib/reads'
import { LocalRequest } from '../testing/localRequest'
import { takeTold } from './answers'
import { api, setTransport } from './api'
import { createTransport } from './transport'

const probe = api.injectEndpoints({
  endpoints: (b) => ({
    tabRead: b.query<{ from?: string } | null, string>({ query: (path) => ({ path }) }),
  }),
})

let seen: string[] = []
let refuses = false
let answer: (() => Response) | null = null
let flight = Promise.resolve()
let arrives = () => {}

const settle = (turns = 12): Promise<void> =>
  turns === 0 ? Promise.resolve() : new Promise((r) => setTimeout(r, 0)).then(() => settle(turns - 1))

const readAhead = (store: AppStore) =>
  readAs('ahead', () => store.dispatch(probe.endpoints.tabRead.initiate('tab', { subscribe: false })))

const open = (store: AppStore) => store.dispatch(probe.endpoints.tabRead.initiate('tab'))

const shown = (store: AppStore) => probe.endpoints.tabRead.select('tab')(store.getState())

beforeEach(() => {
  seen = []
  refuses = false
  answer = null
  flight = Promise.resolve()
  setTransport(createTransport('local'))
  vi.stubGlobal('Request', LocalRequest)
  vi.stubGlobal('fetch', async (r: Request) => {
    const how = r.headers.get('Mitoshi-Read') ?? 'plain'
    seen.push(how)
    if (how !== 'ahead') return Response.json({ from: how })
    await flight
    if (answer) return answer()
    return refuses
      ? new Response(null, { status: 204, headers: { 'Mitoshi-Held': 'no' } })
      : Response.json({ from: how })
  })
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

describe('an answer that was read ahead', () => {
  it('is on screen at the click, and the click asks whether it is still right, once', async () => {
    const store = createStore()
    await readAhead(store)
    void open(store)
    expect(shown(store).data).toEqual({ from: 'ahead' })
    void open(store)
    await settle()
    expect(seen).toEqual(['ahead', 'plain'])
    expect(shown(store).data).toEqual({ from: 'plain' })
  })

  it('is not read again with every part of the page that shows it later', async () => {
    const store = createStore()
    await readAhead(store)
    void open(store)
    await settle()
    void open(store)
    await settle()
    expect(seen).toEqual(['ahead', 'plain'])
  })

  for (const no of [false, true])
    it(`gives way to the ordinary request of a click before it is here: ${no ? 'refused' : 'at hand'}`, async () => {
      flight = new Promise((r) => (arrives = r))
      refuses = no
      const store = createStore()
      void readAhead(store)
      const clicked = open(store)
      arrives()
      expect((await clicked).data).toEqual({ from: 'plain' })
      await settle()
      expect(seen).toEqual(['ahead', 'plain'])
    })

  it('is read again from what the server has at hand when it changed and nobody opened it', async () => {
    const store = createStore()
    await readAhead(store)
    store.dispatch(takeTold([{ address: 'tab', at: null, changed: true }]))
    await settle()
    expect(seen).toEqual(['ahead', 'ahead'])
    void open(store)
    await settle()
    store.dispatch(takeTold([{ address: 'tab', at: null, changed: true }]))
    await settle()
    expect(seen).toEqual(['ahead', 'ahead', 'plain', 'held'])
  })
})

describe('a read ahead that the server refuses', () => {
  it('leaves no trace, and the click reads as if nothing had been asked', async () => {
    refuses = true
    const store = createStore()
    await readAhead(store)
    expect(store.getState().api.queries).toEqual({})
    const { data, isError } = await open(store)
    expect({ data, isError }).toEqual({ data: { from: 'plain' }, isError: false })
    expect(seen).toEqual(['ahead', 'plain'])
  })

  it('is the same with an error, which is for the click to show', async () => {
    answer = () => Response.json({ title: 'Not Found' }, { status: 404 })
    const store = createStore()
    await readAhead(store)
    expect(store.getState().api.queries).toEqual({})
  })

  it('is not the empty answer of a route that has nothing', async () => {
    answer = () => new Response(null, { status: 204 })
    const store = createStore()
    await readAhead(store)
    expect(shown(store)).toMatchObject({ isSuccess: true, data: null })
  })
})
