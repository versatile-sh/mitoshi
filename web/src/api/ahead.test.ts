import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../app/store'
import { ahead, keepAhead, type Needed } from './ahead'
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
let slow: Promise<void> | null = null
let waiting: (() => void)[] = []
const page = { hidden: false, look: () => {} }

const tab = (path: string, ofGitHub = false) => ahead(probe.endpoints.tab, path, { ofGitHub })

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

const gate = () => {
  let pass: (() => void) | undefined
  const passed = new Promise<void>((done) => (pass = done))
  return { passed, open: () => pass?.() }
}

const opened = (needed: Needed) => {
  const store = createStore()
  return { store, leave: keepAhead(store, needed) }
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  seen = []
  bodies = {}
  slow = null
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
    await slow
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

describe('an answer of GitHub that was asked ahead', () => {
  it('is checked when a tab opens with it, and once', async () => {
    const { store } = opened(() => [tab('prs', true)])
    await idle()
    const first = open(store, 'prs')
    await settle()
    expect(seen).toEqual(['prs held', 'prs plain'])
    first.unsubscribe()
    void open(store, 'prs')
    await settle()
    expect(seen).toEqual(['prs held', 'prs plain'])
  })

  it('is checked after it arrived when its tab opened before that', async () => {
    const held = gate()
    slow = held.passed
    const { store } = opened(() => [tab('prs', true)])
    await idle()
    void open(store, 'prs')
    await settle()
    expect(seen).toEqual(['prs held'])
    held.open()
    await settle()
    expect(seen).toEqual(['prs held', 'prs plain'])
  })

  it('is checked when the tab opens after the page was left and opened again', async () => {
    const { store, leave } = opened(() => [tab('prs', true)])
    await idle()
    leave()
    keepAhead(store, () => [tab('prs', true)])
    await idle()
    void open(store, 'prs')
    await settle()
    expect(seen).toEqual(['prs held', 'prs plain'])
  })

  it('leaves what the server works out by itself as it is', async () => {
    const { store } = opened(() => [tab('findings')])
    await idle()
    void open(store, 'findings')
    await settle()
    expect(seen).toEqual(['findings held'])
  })
})
