import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../app/store'
import {
  AGAIN_AFTER_MS,
  ahead,
  AIM_MS,
  AT_ONCE,
  keepAhead,
  nearest,
  ROW_AIM_MS,
  rowsAhead,
  type Ahead,
  type Kept,
  type Needed,
} from './ahead'
import { api, setTransport } from './api'
import { createTransport } from './transport'

const probe = api.injectEndpoints({
  endpoints: (b) => ({
    tab: b.query<{ next?: string }, string>({ query: (path) => ({ path }), providesTags: ['Live'] }),
  }),
})

let seen: string[] = []
let bodies: Record<string, object> = {}
let atHand: string[] = []
let waiting: (() => void)[] = []
let slow = Promise.resolve()
let arrives = () => {}
const page = { hidden: false, look: () => {}, saves: false }

const free = (path: string) => ahead(probe.endpoints.tab, path)

const paid = (path: string, tab = 'prs') => ahead(probe.endpoints.tab, path, { tab })

const costly = (path: string) => ahead(probe.endpoints.tab, path, { tab: 'prs', costly: true })

const THE_STORE_TELLS_WITHIN_MS = 600

const settle = async (): Promise<void> => {
  await vi.advanceTimersByTimeAsync(THE_STORE_TELLS_WITHIN_MS)
}

const idle = async (): Promise<void> => {
  await settle()
  waiting.shift()?.()
  await settle()
}

const open = (store: ReturnType<typeof createStore>, path: string) =>
  store.dispatch(probe.endpoints.tab.initiate(path))

const always =
  (...all: Ahead[]): Needed =>
  () =>
    all

const opened = (needed: Needed, kept?: Kept) => {
  const store = createStore()
  return { store, ...keepAhead(store, needed, kept) }
}

const held = (store: ReturnType<typeof createStore>) => Object.keys(store.getState().api.queries)

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] })
  seen = []
  bodies = {}
  atHand = []
  waiting = []
  slow = Promise.resolve()
  page.hidden = false
  page.saves = false
  setTransport({ mode: 'server', url: ({ path }) => `http://127.0.0.1/api/${path}`, stream: () => null })
  vi.stubGlobal('location', { pathname: '/', search: '' })
  vi.stubGlobal('window', {
    requestIdleCallback: (run: () => void) => waiting.push(run),
    cancelIdleCallback: () => (waiting = []),
  })
  vi.stubGlobal('document', {
    get hidden() {
      return page.hidden
    },
    addEventListener: (_: string, look: () => void) => (page.look = look),
    removeEventListener: () => (page.look = () => {}),
  })
  vi.stubGlobal('navigator', {
    get connection() {
      return { saveData: page.saves }
    },
  })
  vi.stubGlobal('fetch', async (r: Request) => {
    const path = new URL(r.url).pathname.slice('/api/'.length)
    const how = r.headers.get('Mitoshi-Read') ?? 'plain'
    seen.push(`${path} ${how}`)
    await slow
    if (how === 'ahead' && !atHand.includes(path))
      return new Response(null, { status: 204, headers: { 'Mitoshi-Held': 'no' } })
    return Response.json(bodies[path] ?? {})
  })
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('what costs GitHub nothing', () => {
  it('is asked once the browser is idle, from what the server holds', async () => {
    opened(always(free('one'), free('two')))
    await settle()
    expect(seen).toEqual([])
    await idle()
    expect(seen).toEqual(['one held', 'two held'])
    expect(waiting).toEqual([])
  })

  it('is not asked again when it is here', async () => {
    const store = createStore()
    await open(store, 'one')
    seen = []
    keepAhead(store, always(free('one')))
    await idle()
    expect(seen).toEqual([])
  })

  it('can depend on the answer of another one', async () => {
    bodies['runs'] = { next: 'run' }
    const runs = free('runs')
    opened((state) => {
      const next = runs.answer(state).data
      return next && 'next' in next && next.next ? [runs, free(next.next)] : [runs]
    })
    await idle()
    await idle()
    expect(seen).toEqual(['runs held', 'run held'])
  })

  it('comes back after a refresh made the answers that nobody shows go away', async () => {
    const { store } = opened(always(free('one')))
    await idle()
    store.dispatch(api.util.invalidateTags(['Live']))
    await idle()
    expect(seen).toEqual(['one held', 'one held'])
  })

  it('is asked once when the server refuses it', async () => {
    vi.stubGlobal('fetch', async (r: Request) => {
      seen.push(`${new URL(r.url).pathname.slice('/api/'.length)} held`)
      return Response.json({ title: 'Not Found' }, { status: 404 })
    })
    opened(always(free('gone')))
    await idle()
    await idle()
    expect(seen).toEqual(['gone held'])
  })

  it('waits while the window is not on screen', async () => {
    page.hidden = true
    opened(always(free('one')))
    await idle()
    expect(seen).toEqual([])
    page.hidden = false
    page.look()
    await idle()
    expect(seen).toEqual(['one held'])
  })

  it('is not asked for a page that was left', async () => {
    const { leave } = opened(always(free('one')))
    leave()
    await idle()
    expect(seen).toEqual([])
  })
})

describe('what the server may have to ask GitHub for', () => {
  it('is taken from what the server has at hand once the browser is idle', async () => {
    atHand = ['prs']
    const { store } = opened(always(paid('prs')))
    await idle()
    expect(seen).toEqual(['prs ahead'])
    expect(held(store)).toHaveLength(1)
  })

  it('leaves nothing behind when the server does not have it, and is not asked for again soon', async () => {
    const { store } = opened(always(paid('prs')))
    await idle()
    await idle()
    expect(seen).toEqual(['prs ahead'])
    expect(held(store)).toEqual([])
    vi.setSystemTime(Date.now() + AGAIN_AFTER_MS.refused)
    page.look()
    await idle()
    expect(seen).toEqual(['prs ahead', 'prs ahead'])
  })

  it('is read a few at a time, those of the nearest tabs first', async () => {
    const all = ['far', 'near', 'open', 'next', 'last']
    atHand = all
    opened(always(...all.map((path) => paid(path, path)), free('runs')), {
      near: () => ['open', 'next', 'near', 'far', 'last'],
    })
    await idle()
    expect(seen).toEqual(['runs held', 'open ahead', 'next ahead'])
    expect(seen).toHaveLength(AT_ONCE)
    await idle()
    expect(seen.slice(AT_ONCE)).toEqual(['near ahead', 'far ahead', 'last ahead'])
  })

  it('waits until the page has what it shows', async () => {
    atHand = ['prs']
    slow = new Promise((r) => (arrives = r))
    const { store } = opened(always(paid('prs')))
    void open(store, 'page')
    await idle()
    expect(seen).toEqual(['page plain'])
    arrives()
    await settle()
    await idle()
    expect(seen).toEqual(['page plain', 'prs ahead'])
  })

  it('is not brought to a reader whose browser saves data, before somebody is about to open it', async () => {
    page.saves = true
    atHand = ['prs']
    const { aim } = opened(always(paid('prs'), free('runs')))
    await idle()
    expect(seen).toEqual([])
    aim(['prs'], true)
    await settle()
    expect(seen).toEqual(['prs plain'])
  })

  it('is not read ahead from sample files', async () => {
    setTransport({ mode: 'demo', url: ({ path }) => `http://127.0.0.1/api/${path}`, stream: () => null })
    opened(always(paid('prs'), free('runs')))
    await idle()
    await idle()
    expect(seen).toEqual(['runs plain'])
  })

  it('is asked for by somebody who is about to open its tab', async () => {
    const { aim } = opened(always(paid('prs')))
    await idle()
    seen = []
    aim(['prs'])
    await settle()
    expect(seen).toEqual(['prs plain'])
  })

  it('is not asked for before the click when it costs a request for each job', async () => {
    const { aim } = opened(always(costly('prs')))
    aim(['prs'], true)
    await settle()
    expect(seen).toEqual([])
    await idle()
    expect(seen).toEqual(['prs ahead'])
  })

  it('is not asked by a pointer that only crosses the tabs', async () => {
    const { aim } = opened(always(paid('prs')))
    aim(['prs'])
    await vi.advanceTimersByTimeAsync(AIM_MS - 1)
    aim([])
    await settle()
    expect(seen).toEqual([])
  })

  it('is asked at once when the tab is pressed', async () => {
    const { aim } = opened(always(paid('prs')))
    aim(['prs'], true)
    await vi.advanceTimersByTimeAsync(AIM_MS - 1)
    expect(seen).toEqual(['prs plain'])
  })

  it('is not asked for another tab than the one that is meant', async () => {
    const { aim } = opened(always(paid('prs')))
    aim(['logs'], true)
    await settle()
    expect(seen).toEqual([])
  })

  it('brings what depends on its answer without another look at the tab', async () => {
    bodies['runs'] = { next: 'run' }
    const runs = paid('runs')
    const { aim } = opened((state) => {
      const next = runs.answer(state).data
      return next && 'next' in next && next.next ? [runs, paid(next.next)] : [runs]
    })
    aim(['prs'])
    await settle()
    await settle()
    expect(seen).toEqual(['runs plain', 'run plain'])
  })

  it('is asked once, however often the pointer comes back', async () => {
    const { aim } = opened(always(paid('prs')))
    aim(['prs'])
    await settle()
    aim([])
    aim(['prs'])
    await settle()
    expect(seen).toEqual(['prs plain'])
  })

  it('costs nothing by itself when a refresh made its answer go away', async () => {
    const { store, aim } = opened(always(paid('prs')))
    aim(['prs'])
    await settle()
    aim([])
    store.dispatch(api.util.invalidateTags(['Live']))
    await idle()
    expect(seen).toEqual(['prs plain', 'prs ahead'])
    aim(['prs'])
    await settle()
    expect(seen).toEqual(['prs plain', 'prs ahead', 'prs plain'])
  })

  it('is not asked when the page was left in the meantime', async () => {
    const { aim, leave } = opened(always(paid('prs')))
    aim(['prs'])
    leave()
    await settle()
    expect(seen).toEqual([])
  })
})

const itself = (row: string): string => row

const pages = (needs: (row: string) => Needed = (row) => always(paid(row))) =>
  rowsAhead(createStore(), itself, needs)

const withItsRun =
  (row: string): Needed =>
  (state) => {
    const first = paid(row)
    const next = first.answer(state).data?.next
    return next ? [first, paid(next), costly('caches')] : [first]
  }

describe('the page behind a row', () => {
  it('is asked for by the ordinary request once the pointer stays on the row', async () => {
    const aim = pages()
    aim('one')
    await vi.advanceTimersByTimeAsync(ROW_AIM_MS - 1)
    aim('one')
    expect(seen).toEqual([])
    await settle()
    expect(seen).toEqual(['one plain'])
  })

  it('is not asked for by a pointer that only crosses the row, or leaves the list', async () => {
    const aim = pages()
    aim('one')
    await vi.advanceTimersByTimeAsync(ROW_AIM_MS - 1)
    aim('two')
    await vi.advanceTimersByTimeAsync(ROW_AIM_MS - 1)
    aim(null)
    await settle()
    expect(seen).toEqual([])
  })

  it('is asked for at once by a click, before the pointer stayed', async () => {
    pages()('one', true)
    await vi.advanceTimersByTimeAsync(0)
    expect(seen).toEqual(['one plain'])
  })

  it('is asked for once', async () => {
    const aim = pages()
    aim('one')
    await settle()
    aim(null)
    aim('one')
    await settle()
    aim('one', true)
    await settle()
    expect(seen).toEqual(['one plain'])
  })

  it('waits for the page of the row before, and is left out when the pointer went on', async () => {
    const aim = pages()
    slow = new Promise((r) => (arrives = r))
    aim('one')
    await settle()
    aim('two')
    await settle()
    aim('three')
    await settle()
    expect(seen).toEqual(['one plain'])
    arrives()
    await settle()
    expect(seen).toEqual(['one plain', 'three plain'])
  })

  it('comes with what depends on its first answer, and without what costs a request for each job', async () => {
    bodies['one'] = { next: 'run' }
    pages(withItsRun)('one')
    await settle()
    expect(seen).toEqual(['one plain', 'run plain'])
  })

  it('comes without the rest when the pointer went on meanwhile, and with it when the pointer is back', async () => {
    bodies['one'] = { next: 'run' }
    const aim = pages(withItsRun)
    slow = new Promise((r) => (arrives = r))
    aim('one')
    await settle()
    aim(null)
    arrives()
    await settle()
    expect(seen).toEqual(['one plain'])
    aim('one')
    await settle()
    expect(seen).toEqual(['one plain', 'run plain'])
  })

  it('comes whole for a row that was opened, although the list is gone', async () => {
    bodies['one'] = { next: 'run' }
    const aim = pages(withItsRun)
    slow = new Promise((r) => (arrives = r))
    aim('one', true)
    aim(null)
    arrives()
    await settle()
    expect(seen).toEqual(['one plain', 'run plain'])
  })

  it('is not asked for by a browser that saves data', async () => {
    page.saves = true
    const aim = pages()
    aim('one')
    await settle()
    aim('one', true)
    await settle()
    expect(seen).toEqual([])
  })
})

describe('the tabs nearest to the open one', () => {
  it('come first, the one after it before the one in front of it', () => {
    expect(nearest(['a', 'b', 'c', 'd', 'e'], 'b')).toEqual(['b', 'c', 'a', 'd', 'e'])
    expect(nearest(['a', 'b', 'c'], 'c')).toEqual(['c', 'b', 'a'])
  })

  it('are those of the strip from its start when the open one is not in it', () => {
    expect(nearest(['a', 'b', 'c'], 'x')).toEqual(['a', 'b', 'c'])
  })
})
