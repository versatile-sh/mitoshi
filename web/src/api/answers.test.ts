import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { lastLook, lookAt, lookAtLists } from '../app/refresh'
import { createStore } from '../app/store'
import type { LiveEvent } from '../model/types'
import { LocalRequest } from '../testing/localRequest'
import { hearNews, readAgain, readShown, readTold, takeTold } from './answers'
import { api, setTransport } from './api'
import { openStream } from './stream'
import { createTransport } from './transport'

type Seen = { path: string; read: string | null }
type Answer = { status?: number; body: unknown; after?: Promise<void> }

const probe = api.injectEndpoints({
  endpoints: (b) => ({
    probe: b.query<Record<string, unknown>, string>({ query: (path) => ({ path }) }),
    probeOfFollows: b.query<unknown, void>({ query: () => ({ path: 'follows' }), providesTags: ['Follows'] }),
    probeOfTwo: b.query<string, string>({
      queryFn: async (path, _, __, ask) => {
        await ask({ path })
        await ask({ path: `${path}/more` })
        return { data: path }
      },
    }),
  }),
})

const seen: Seen[] = []
let answers: Record<string, () => Answer> = {}

const settle = (turns = 12): Promise<void> =>
  turns === 0 ? Promise.resolve() : new Promise((r) => setTimeout(r, 0)).then(() => settle(turns - 1))

const event = (type: string, data: unknown): LiveEvent => ({ seq: 0, rev: 0, t: '', type, data })

const told = (path: string, changed: boolean, at?: string) =>
  readTold({ seq: 0, rev: 0, t: '', type: 'answer', data: { path, changed, ...(at ? { at } : {}) } })

const open = (store: ReturnType<typeof createStore>, path: string) =>
  store.dispatch(probe.endpoints.probe.initiate(path))

const dataOf = (store: ReturnType<typeof createStore>, path: string) =>
  probe.endpoints.probe.select(path)(store.getState()).data

beforeEach(() => {
  seen.length = 0
  answers = {}
  setTransport(createTransport('local'))
  vi.stubGlobal('Request', LocalRequest)
  vi.stubGlobal('fetch', async (r: Request) => {
    const path = new URL(r.url).pathname.slice('/api/'.length)
    seen.push({ path, read: r.headers.get('Mitoshi-Read') })
    const answer = answers[path]?.() ?? { body: {} }
    await answer.after
    return new Response(JSON.stringify(answer.body), {
      status: answer.status ?? 200,
      headers: { 'content-type': 'application/json' },
    })
  })
})

afterEach(() => {
  vi.useRealTimers()
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

describe('readTold', () => {
  it('takes only an answer with an address', () => {
    expect(readTold(event('answer', { path: 'pr?number=1', changed: true }))).toEqual({
      address: 'pr?number=1',
      at: null,
      changed: true,
    })
    expect(readTold(event('runs', []))).toBe(null)
    expect(readTold(event('answer', { changed: true }))).toBe(null)
    expect(readTold(event('answer', 'pr'))).toBe(null)
  })
})

describe('an answer that changed behind the page', () => {
  it('is read again from what the server holds, once, and changes in place', async () => {
    let title = 'before'
    answers['pr'] = () => ({ body: { title } })
    const store = createStore()
    await open(store, 'pr')
    title = 'after'
    const one = told('pr', true)
    if (one) store.dispatch(takeTold([one, one]))
    expect(dataOf(store, 'pr')).toEqual({ title: 'before' })
    await settle()
    expect(dataOf(store, 'pr')).toEqual({ title: 'after' })
    expect(seen).toEqual([
      { path: 'pr', read: null },
      { path: 'pr', read: 'held' },
    ])
  })

  it('is read again after the answer that is still on its way', async () => {
    const gate = new EventTarget()
    const opened = new Promise<void>((r) => gate.addEventListener('open', () => r(), { once: true }))
    let n = 0
    answers['pr'] = () => {
      n += 1
      return n === 1 ? { body: { n }, after: opened } : { body: { n } }
    }
    const store = createStore()
    const first = open(store, 'pr')
    await settle()
    const one = told('pr', true)
    if (one) store.dispatch(takeTold([one]))
    await settle()
    expect(seen.length).toBe(1)
    gate.dispatchEvent(new Event('open'))
    await first
    await settle()
    expect(dataOf(store, 'pr')).toEqual({ n: 2 })
  })

  it('is read again for every query that asked for it, and leaves the others alone', async () => {
    const store = createStore()
    await open(store, 'run')
    await open(store, 'pr')
    await store.dispatch(probe.endpoints.probeOfTwo.initiate('run'))
    seen.length = 0
    const one = told('run', true)
    if (one) store.dispatch(takeTold([one]))
    await settle()
    expect(seen.map((s) => `${s.path} ${s.read}`).toSorted()).toEqual([
      'run held',
      'run held',
      'run/more held',
    ])
  })
})

describe('an answer that was checked and is still right', () => {
  it('gets its new age and asks for nothing', async () => {
    answers['pr'] = () => ({ body: { title: 'a', at: '2026-12-22T10:00:00Z', reading: 2 } })
    const store = createStore()
    await open(store, 'pr')
    const one = told('pr', false, '2026-12-22T11:00:00Z')
    if (one) store.dispatch(takeTold([one]))
    await settle()
    expect(dataOf(store, 'pr')).toEqual({ title: 'a', at: '2026-12-22T11:00:00Z' })
    expect(seen.length).toBe(1)
  })

  it('keeps the age it had when the check could not be made', async () => {
    answers['pr'] = () => ({ body: { at: '2026-12-22T10:00:00Z', reading: 1 } })
    const store = createStore()
    await open(store, 'pr')
    const one = told('pr', false)
    if (one) store.dispatch(takeTold([one]))
    await settle()
    expect(dataOf(store, 'pr')).toEqual({ at: '2026-12-22T10:00:00Z' })
  })
})

describe('what every stream tells', () => {
  it('is taken here when it is about an answer or the followed runs, and left to the page otherwise', async () => {
    const store = createStore()
    await open(store, 'pr')
    await store.dispatch(probe.endpoints.probeOfFollows.initiate())
    seen.length = 0
    const news = hearNews(store.dispatch)
    expect(news.take(event('follows', null))).toBe(true)
    expect(news.take(event('runs', []))).toBe(false)
    await settle()
    expect(seen).toEqual([{ path: 'follows', read: null }])
    expect(news.take(event('answer', { path: 'pr', changed: true }))).toBe(true)
    await settle()
    expect(seen.slice(1)).toEqual([{ path: 'pr', read: 'held' }])
    news.stop()
  })

  it('does not read again what the stream brings itself, and says that it is checked', async () => {
    const store = createStore()
    answers['pr'] = () => ({ body: { title: 'one', reading: 1 } })
    await open(store, 'pr')
    seen.length = 0
    const news = hearNews(store.dispatch, (address) => address === 'pr')
    news.take(event('answer', { path: 'pr', changed: true }))
    await settle()
    expect(seen).toEqual([])
    expect(dataOf(store, 'pr')).toEqual({ title: 'one' })
    news.stop()
  })
})

describe('a person who refreshes', () => {
  it('has the server ask GitHub for what is on screen and for nothing else', async () => {
    const store = createStore()
    await open(store, 'pr')
    const left = open(store, 'prs')
    await left
    left.unsubscribe()
    seen.length = 0
    store.dispatch(readAgain('fresh'))
    await settle()
    expect(seen).toEqual([{ path: 'pr', read: 'fresh' }])
  })

  it('still sees what the server holds when GitHub cannot be asked', async () => {
    answers['pr'] = () => ({ body: { n: 1 } })
    const store = createStore()
    await open(store, 'pr')
    let n = 1
    answers['pr'] = () => {
      n += 1
      return n === 2 ? { status: 429, body: {} } : { body: { n } }
    }
    store.dispatch(readAgain('fresh'))
    await settle()
    expect(seen.map((s) => s.read)).toEqual([null, 'fresh', 'held'])
    expect(dataOf(store, 'pr')).toEqual({ n: 3 })
  })
})

const afterAPageBefore = async () => {
  answers['sync'] = () => ({ body: [] })
  answers['trends'] = () => ({ body: [] })
  const store = createStore()
  await store.dispatch(api.endpoints.sync.initiate({ org: '' }))
  const left = store.dispatch(api.endpoints.trends.initiate({ repo: 'o/a' }))
  await left
  left.unsubscribe()
  seen.length = 0
  return store
}

describe('a timer that reads the page again', () => {
  it('asks for what is on screen and leaves the page before ready to be shown again', async () => {
    const store = await afterAPageBefore()
    store.dispatch(readShown())
    await settle()
    expect(seen).toEqual([{ path: 'sync', read: null }])
    expect(api.endpoints.trends.select({ repo: 'o/a' })(store.getState()).data).toEqual([])
  })

  it('leaves out what was read a moment ago', async () => {
    const store = await afterAPageBefore()
    store.dispatch(readShown(5000))
    await settle()
    expect(seen).toEqual([])
  })
})

describe('a run that is read again', () => {
  it('says whether a person asked for it or a timer', async () => {
    const store = createStore()
    answers['refresh'] = () => ({ body: [] })
    const arg = { repos: ['o/a'], run: { id: 7, attempt: 1 } }
    await store.dispatch(api.endpoints.refresh.initiate({ ...arg, asked: true }))
    await store.dispatch(api.endpoints.refresh.initiate(arg))
    expect(seen).toEqual([
      { path: 'refresh', read: 'fresh' },
      { path: 'refresh', read: null },
    ])
  })
})

class FakeStream extends EventTarget {
  public static readonly CLOSED = 2
  public static last: FakeStream | null = null
  public readyState = 0

  public constructor() {
    super()
    FakeStream.last = this
  }

  public close(): void {
    this.readyState = FakeStream.CLOSED
  }
}

const lookedAt = (next_s?: number) => () => ({
  body: [{ repo: 'o/a', synced_at: null, syncing: false, stored: 1, next_s }],
})

describe('a run that is open and goes on', () => {
  const look = lookAt('o/a', { run: { id: 7, attempt: 1 } })

  it.each([
    [5, 5000],
    [0.2, 1000],
    [7200, 3_600_000],
    [undefined, 15_000],
  ])('is asked for in the pace that the server names, within limits: %s s', async (next, wait) => {
    answers['refresh'] = lookedAt(next)
    expect(await createStore().dispatch(look)).toBe(wait)
  })

  it('is asked for in the usual pace after a look that failed', async () => {
    answers['refresh'] = () => ({ status: 502, body: {} })
    expect(await createStore().dispatch(look)).toBe(15_000)
  })

  it('notes when it was looked at, twice a minute at most, and nothing when the look failed', async () => {
    const start = Date.now()
    const noteAfter = async (ms: number, status = 200): Promise<number | undefined> => {
      vi.useFakeTimers({ toFake: ['Date'], now: start + ms })
      answers['refresh'] = () => ({ ...lookedAt(5)(), status })
      await createStore().dispatch(look)
      return lastLook.get()?.at
    }
    lastLook.set(null)
    expect(await noteAfter(0, 502)).toBeUndefined()
    expect(await noteAfter(0)).toBe(start)
    expect(await noteAfter(29_000)).toBe(start)
    expect(await noteAfter(30_000)).toBe(start + 30_000)
    expect(await noteAfter(60_000, 502)).toBe(start + 30_000)
  })

  it('has what nothing was told about read again rarely where the server wants to be asked rarely', async () => {
    vi.stubGlobal('EventSource', FakeStream)
    const store = await afterAPageBefore()
    answers['refresh'] = lookedAt(60)
    const close = openStream('stream', { onEvent: () => {}, onReconnect: () => {} })
    FakeStream.last?.dispatchEvent(new Event('open'))
    const readAfter = async (ms: number): Promise<string[]> => {
      vi.useFakeTimers({ toFake: ['Date'], now: Date.now() + ms })
      seen.length = 0
      await store.dispatch(look)
      await settle()
      return seen.map((s) => s.path)
    }
    expect(await readAfter(300_000)).toEqual(['refresh'])
    expect(await readAfter(61_000)).toEqual(['refresh', 'sync'])
    close()
  })

  it('has its page read again at once where no stream can tell what changed, else once a minute', async () => {
    vi.stubGlobal('EventSource', FakeStream)
    const store = await afterAPageBefore()
    answers['refresh'] = lookedAt(5)
    const close = openStream('stream', { onEvent: () => {}, onReconnect: () => {} })
    const looks = async (): Promise<string[]> => {
      seen.length = 0
      await store.dispatch(look)
      await settle()
      return seen.map((s) => s.path)
    }
    const connecting = await looks()
    FakeStream.last?.dispatchEvent(new Event('open'))
    const live = await looks()
    vi.useFakeTimers({ toFake: ['Date'], now: Date.now() + 61_000 })
    const aMinuteLater = await looks()
    FakeStream.last?.dispatchEvent(new Event('error'))
    const lost = await looks()
    FakeStream.last?.dispatchEvent(new Event('open'))
    close()
    const closed = await looks()
    expect({ connecting, live, aMinuteLater, lost, closed }).toEqual({
      connecting: ['refresh', 'sync'],
      live: ['refresh'],
      aMinuteLater: ['refresh', 'sync'],
      lost: ['refresh', 'sync'],
      closed: ['refresh', 'sync'],
    })
  })
})

const manyRepos = Array.from({ length: 55 }, (_, i) => `o/r${i}`)

describe('the lists of runs on a page', () => {
  it('are looked at in one call however many they are, and again when the first of them is due', async () => {
    answers['refresh'] = lookedAt(20)
    const looks = vi.spyOn(api.endpoints.refresh, 'initiate')
    const store = createStore()
    expect(await store.dispatch(lookAtLists(manyRepos))).toBe(20_000)
    await store.dispatch(lookAtLists([...manyRepos, 'other/r']))
    await store.dispatch(lookAtLists(manyRepos.slice(0, 25)))
    expect(looks.mock.calls.map(([arg]) => [arg.repos.length, arg.org, arg.look, arg.asked])).toEqual([
      [0, 'o', 55, undefined],
      [0, undefined, 56, undefined],
      [25, undefined, 25, undefined],
    ])
    looks.mockRestore()
  })

  it('are looked at rarely where only the menu counts their runs', async () => {
    answers['refresh'] = lookedAt(60)
    const looks = vi.spyOn(api.endpoints.refresh, 'initiate')
    seen.length = 0
    expect(await createStore().dispatch(lookAtLists(['o/a', 'o/b'], 0))).toBe(60_000)
    expect(looks.mock.calls.map(([arg]) => [arg.repos, arg.look])).toEqual([[['o/a', 'o/b'], 0]])
    looks.mockRestore()
  })

  it('are read again by the page only where no stream can tell what changed', async () => {
    vi.stubGlobal('EventSource', FakeStream)
    const store = await afterAPageBefore()
    answers['refresh'] = lookedAt(60)
    seen.length = 0
    expect(await store.dispatch(lookAtLists(['o/a']))).toBe(60_000)
    await settle()
    expect(seen.map((s) => s.path)).toEqual(['refresh', 'sync'])
    const close = openStream('stream', { onEvent: () => {}, onReconnect: () => {} })
    FakeStream.last?.dispatchEvent(new Event('open'))
    seen.length = 0
    await store.dispatch(lookAtLists(['o/a']))
    await settle()
    expect(seen.map((s) => s.path)).toEqual(['refresh'])
    close()
  })
})

describe('the demo', () => {
  it('asks its files as they are', async () => {
    setTransport(createTransport('demo'))
    const store = createStore()
    await open(store, 'pr')
    store.dispatch(readAgain('fresh'))
    await settle()
    expect(seen.map((s) => s.read)).toEqual([null, null])
  })

  it('reads a refresh like every other file, since nothing there takes a POST', async () => {
    const methods: string[] = []
    vi.stubGlobal('fetch', async (r: Request) => {
      methods.push(r.method)
      return new Response('[]', { headers: { 'content-type': 'application/json' } })
    })
    setTransport(createTransport('demo'))
    await createStore().dispatch(api.endpoints.refresh.initiate({ repos: ['octo/app'] }))
    expect(methods).toEqual(['GET'])
  })
})
