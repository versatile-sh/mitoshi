import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../app/store'
import { ahead, AIM_MS, keepAhead, type Ahead, type Needed } from './ahead'
import { api, setTransport } from './api'
import { createTransport } from './transport'

const probe = api.injectEndpoints({
  endpoints: (b) => ({
    tab: b.query<{ next?: string }, string>({ query: (path) => ({ path }), providesTags: ['Live'] }),
  }),
})

type Seen = `${string} ${'held' | 'plain'}`

let seen: Seen[] = []
let bodies: Record<string, object> = {}
let waiting: (() => void)[] = []
const page = { hidden: false, look: () => {} }

const tab = (path: string) => ahead(probe.endpoints.tab, path)

const costly = (path: string) => ahead(probe.endpoints.tab, path, { tab: 'prs' })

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

const opened = (needed: Needed) => {
  const store = createStore()
  return { store, ...keepAhead(store, needed) }
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  seen = []
  bodies = {}
  waiting = []
  page.hidden = false
  setTransport({ mode: 'server', url: ({ path }) => `http://127.0.0.1/api/${path}`, stream: () => null })
  vi.stubGlobal('location', { hash: '', search: '', pathname: '/' })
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
  vi.stubGlobal('fetch', async (r: Request) => {
    const path = new URL(r.url).pathname.slice('/api/'.length)
    seen.push(`${path} ${r.headers.get('Mitoshi-Read') === 'held' ? 'held' : 'plain'}`)
    return Response.json(bodies[path] ?? {})
  })
})

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe('what the tabs of a page ask for', () => {
  it('is asked once the browser is idle, from what the server holds', async () => {
    opened(() => [tab('one'), tab('two')])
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
    keepAhead(store, () => [tab('one')])
    await idle()
    expect(seen).toEqual([])
  })

  it('can depend on the answer of another one', async () => {
    bodies['runs'] = { next: 'run' }
    const runs = tab('runs')
    opened((state) => {
      const next = runs.answer(state).data
      return next && 'next' in next && next.next ? [runs, tab(next.next)] : [runs]
    })
    await idle()
    await idle()
    expect(seen).toEqual(['runs held', 'run held'])
  })

  it('comes back after a refresh made the answers that nobody shows go away', async () => {
    const { store } = opened(() => [tab('one')])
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
    opened(() => [tab('gone')])
    await idle()
    await idle()
    expect(seen).toEqual(['gone held'])
  })

  it('waits while the window is not on screen', async () => {
    page.hidden = true
    opened(() => [tab('one')])
    await idle()
    expect(seen).toEqual([])
    page.hidden = false
    page.look()
    await idle()
    expect(seen).toEqual(['one held'])
  })

  it('is not asked for a page that was left', async () => {
    const { leave } = opened(() => [tab('one')])
    leave()
    await idle()
    expect(seen).toEqual([])
  })
})

describe('what the server may have to ask GitHub for', () => {
  it('waits for somebody who is about to open its tab', async () => {
    const { aim } = opened(always(tab('runs'), costly('prs')))
    await idle()
    await idle()
    expect(seen).toEqual(['runs held'])
    aim(['prs'])
    await settle()
    expect(seen).toEqual(['runs held', 'prs plain'])
  })

  it('is not asked by a pointer that only crosses the tabs', async () => {
    const { aim } = opened(always(costly('prs')))
    aim(['prs'])
    await vi.advanceTimersByTimeAsync(AIM_MS - 1)
    aim([])
    await settle()
    expect(seen).toEqual([])
  })

  it('is asked at once when the tab is pressed', async () => {
    const { aim } = opened(always(costly('prs')))
    aim(['prs'], true)
    await vi.advanceTimersByTimeAsync(AIM_MS - 1)
    expect(seen).toEqual(['prs plain'])
  })

  it('is not asked for another tab than the one that is meant', async () => {
    const { aim } = opened(always(costly('prs')))
    aim(['logs'], true)
    await settle()
    expect(seen).toEqual([])
  })

  it('brings what depends on its answer without another look at the tab', async () => {
    bodies['runs'] = { next: 'run' }
    const runs = costly('runs')
    const { aim } = opened((state) => {
      const next = runs.answer(state).data
      return next && 'next' in next && next.next ? [runs, costly(next.next)] : [runs]
    })
    aim(['prs'])
    await settle()
    await settle()
    expect(seen).toEqual(['runs plain', 'run plain'])
  })

  it('is asked once, however often the pointer comes back', async () => {
    const { aim } = opened(always(costly('prs')))
    aim(['prs'])
    await settle()
    aim([])
    aim(['prs'])
    await settle()
    expect(seen).toEqual(['prs plain'])
  })

  it('is not asked again by itself when a refresh made its answer go away', async () => {
    const { store, aim } = opened(always(costly('prs')))
    aim(['prs'])
    await settle()
    aim([])
    store.dispatch(api.util.invalidateTags(['Live']))
    await idle()
    expect(seen).toEqual(['prs plain'])
    aim(['prs'])
    await settle()
    expect(seen).toEqual(['prs plain', 'prs plain'])
  })

  it('is not asked when the page was left in the meantime', async () => {
    const { aim, leave } = opened(always(costly('prs')))
    aim(['prs'])
    leave()
    await settle()
    expect(seen).toEqual([])
  })
})
