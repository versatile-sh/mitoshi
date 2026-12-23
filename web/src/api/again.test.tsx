import type { ReactElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { openBrowser } from '../app/address.fixture'
import { createStore } from '../app/store'
import { keepAsking } from './again'
import { api, setTransport } from './api'
import { useAskedAgain } from './quiet'
import { createTransport } from './transport'

type Answer = { status?: number; body: unknown }

const late: Answer = {
  status: 504,
  body: {
    code: 'timed_out',
    title: 'This took too long',
    detail: 'the answer was not ready within 28 seconds',
    status: 504,
    retry_after_s: 5,
  },
}

const probe = api.injectEndpoints({
  endpoints: (b) => ({
    lateRead: b.query<unknown, string>({ query: (path) => ({ path }) }),
    lateChange: b.mutation<unknown, string>({ query: (path) => ({ path, method: 'POST' }) }),
    lateLog: b.query<string, string>({
      queryFn: async (path) => {
        const res = await fetch(new Request(`/api/${path}`))
        const data: unknown = await res.json()
        return res.ok ? { data: String(data) } : { error: { status: res.status, data } }
      },
    }),
  }),
})

let seen: { path: string; read: string | null }[] = []
let answers: Record<string, Answer[]> = {}
let page: EventTarget & { hidden: boolean }

class LocalRequest extends Request {
  public constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(input instanceof Request ? input : new URL(input, 'http://127.0.0.1/'), init)
  }
}

const show = (hidden: boolean): void => {
  page.hidden = hidden
  page.dispatchEvent(new Event('visibilitychange'))
}

const opened = async (first: Answer) => {
  answers['run'] = [first, ...(answers['run'] ?? [])]
  const store = createStore()
  keepAsking(store)
  const read = store.dispatch(probe.endpoints.lateRead.initiate('run'))
  expect((await read).error).toMatchObject({ status: first.status })
  return { store, read }
}

const asked = (): number => seen.length

const settle = (turns = 12): Promise<void> =>
  turns === 0 ? Promise.resolve() : new Promise((r) => setImmediate(r)).then(() => settle(turns - 1))

const pass = async (ms: number): Promise<void> => {
  await vi.advanceTimersByTimeAsync(ms)
  await settle()
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'] })
  seen = []
  answers = {}
  page = Object.assign(new EventTarget(), { hidden: false })
  setTransport(createTransport('local'))
  openBrowser('/')
  vi.stubGlobal('document', page)
  vi.stubGlobal('Request', LocalRequest)
  vi.stubGlobal('fetch', async (r: Request) => {
    const path = new URL(r.url).pathname.slice('/api/'.length)
    seen.push({ path, read: r.headers.get('Mitoshi-Read') })
    const { status = 200, body } = answers[path]?.shift() ?? { body: { path } }
    return new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } })
  })
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('an answer that was not ready in time', () => {
  it('is asked for again after the wait the server names, in the ordinary way, until it is here', async () => {
    answers['run'] = [late]
    const { store } = await opened(late)
    await pass(4999)
    expect(asked()).toBe(1)
    await pass(1)
    expect(asked()).toBe(2)
    await pass(5000)
    expect(probe.endpoints.lateRead.select('run')(store.getState()).data).toEqual({ path: 'run' })
    await pass(60_000)
    expect(seen).toEqual(Array.from({ length: 3 }, () => ({ path: 'run', read: null })))
  })

  it('comes back for a query that makes its own request', async () => {
    answers['log'] = [late]
    const { store } = await opened(late)
    const log = await store.dispatch(probe.endpoints.lateLog.initiate('log'))
    expect(log.isError).toBe(true)
    await pass(5000)
    expect(probe.endpoints.lateLog.select('log')(store.getState()).isSuccess).toBe(true)
  })

  it('waits while the window is not on screen, and is asked for as soon as it is back', async () => {
    await opened(late)
    show(true)
    await pass(60_000)
    expect(asked()).toBe(1)
    show(false)
    await pass(0)
    expect(asked()).toBe(2)
  })

  it('is left alone once nobody looks at it', async () => {
    const { read } = await opened(late)
    read.unsubscribe()
    await pass(60_000)
    expect(asked()).toBe(1)
  })

  it('is not asked for twice when somebody asked meanwhile', async () => {
    const { read } = await opened(late)
    await pass(2000)
    await read.refetch()
    await pass(60_000)
    expect(asked()).toBe(2)
  })
})

describe('what is never repeated by itself', () => {
  it('is a change, whatever the answer says', async () => {
    answers['change'] = [late]
    const store = createStore()
    keepAsking(store)
    const change = await store.dispatch(probe.endpoints.lateChange.initiate('change'))
    expect(change.error).toMatchObject({ status: 504 })
    await pass(60_000)
    expect(asked()).toBe(1)
  })

  it.each([
    [
      'a failure of another kind',
      { status: 502, body: { code: 'upstream_unavailable', title: 'Bad Gateway' } },
    ],
    [
      'a limit that a person has to know of',
      { status: 429, body: { code: 'rate_limited', retry_after_s: 5 } },
    ],
    ['a time that ran out without a word when to ask again', { status: 504, body: { code: 'timed_out' } }],
  ])('is %s', async (_, answer) => {
    await opened(answer)
    await pass(60_000)
    expect(asked()).toBe(1)
  })
})

const Page = () => {
  const { data, isError, isLoading } = probe.useLateReadQuery('run')
  return <p>{isLoading ? 'loading' : isError ? 'late' : JSON.stringify(data)}</p>
}

const drawn = (store: ReturnType<typeof createStore>, shown: ReactElement = <Page />): string =>
  renderToStaticMarkup(<Provider store={store}>{shown}</Provider>)

describe('a page that is drawn while a late answer is asked for again', () => {
  it('says that it was late, because the wait goes on, and then shows the answer', async () => {
    const { store, read } = await opened(late)
    expect(drawn(store)).toBe('<p>late</p>')
    const second = read.refetch()
    expect(probe.endpoints.lateRead.select('run')(store.getState()).status).toBe('pending')
    expect(drawn(store)).toBe('<p>late</p>')
    await second
    expect(drawn(store)).toBe('<p>{&quot;path&quot;:&quot;run&quot;}</p>')
    read.unsubscribe()
  })

  it('waits for the answer after a failure of any other kind', async () => {
    const { store, read } = await opened({ status: 500, body: { code: 'internal', title: 'x', status: 500 } })
    const second = read.refetch()
    expect(drawn(store)).toBe('<p>loading</p>')
    await second
    read.unsubscribe()
  })
})

const Way = ({ error }: { error: unknown }) => <p>{useAskedAgain(error) ? 'on its way' : 'ended'}</p>

describe('the way of a request that failed', () => {
  it('is known for a failure that was read from an answer as for a refused one', async () => {
    const { store, read } = await opened({ status: 500, body: { code: 'internal', title: 'x', status: 500 } })
    const refused = <Way error={probe.endpoints.lateRead.select('run')(store.getState()).error} />
    expect(drawn(store, refused)).toBe('<p>ended</p>')
    const second = read.refetch()
    expect(drawn(store, refused)).toBe('<p>on its way</p>')
    await second
    expect(drawn(store, refused)).toBe('<p>ended</p>')

    const from = probe.endpoints.lateRead.select('run')(store.getState()).data
    const empty = <Way error={{ status: 0, data: {}, from }} />
    const other = <Way error={{ status: 0, data: {}, from: {} }} />
    expect(drawn(store, empty)).toBe('<p>ended</p>')
    const third = read.refetch()
    expect(drawn(store, empty)).toBe('<p>on its way</p>')
    expect(drawn(store, other)).toBe('<p>ended</p>')
    await third
    read.unsubscribe()
  })
})
