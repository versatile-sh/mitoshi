import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../api/api'
import { createTransport } from '../api/transport'
import { createStore } from './store'
import { hydrate, initialWorkspace, setBoards, setRemote, toggleFavourite } from './workspaceSlice'

const costs = { open: 'costs', list: [{ id: 'costs', name: 'Costs' }] }
const team = { open: 'team', list: [{ id: 'team', name: 'Team' }] }

let device = new Map<string, string>()
let sent: Record<string, unknown>[] = []
let kept: Record<string, unknown> = {}
let isDown = false
let way = Promise.resolve()

const later = async (ms = 700): Promise<void> => {
  await vi.advanceTimersByTimeAsync(ms)
}

const opened = () => {
  const store = createStore()
  store.dispatch(setRemote(true))
  return store
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  device = new Map()
  sent = []
  kept = { org: 'acme', favourites: [], updated_at: '2026-12-18T10:00:00Z' }
  isDown = false
  way = Promise.resolve()
  setTransport({ ...createTransport('server'), url: ({ path }) => `http://127.0.0.1/api/${path}` })
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => device.get(key) ?? null,
    setItem: (key: string, value: string) => device.set(key, value),
    removeItem: (key: string) => device.delete(key),
  })
  vi.stubGlobal('fetch', async (r: Request) => {
    if (isDown) return Response.json({ detail: 'down' }, { status: 503 })
    const body: Record<string, unknown> = JSON.parse(await r.text())
    sent.push(body)
    await way
    kept = { ...kept, ...body, updated_at: `2026-12-19T10:00:0${sent.length}Z` }
    return Response.json(kept)
  })
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
  setTransport(createTransport('demo'))
})

describe('saving the workspace', () => {
  it('sends the dashboards only when they changed here', async () => {
    const store = opened()
    store.dispatch(toggleFavourite('acme/web'))
    await later()
    store.dispatch(setBoards(costs))
    await later()
    expect(sent).toEqual([
      { org: '', favourites: ['acme/web'] },
      { org: '', favourites: ['acme/web'], boards: costs },
    ])
  })

  it('sends a change of the dashboards at once, and a favourite after a quiet moment', async () => {
    const store = opened()
    store.dispatch(setBoards(costs))
    await later(20)
    expect(sent).toHaveLength(1)
    store.dispatch(toggleFavourite('acme/web'))
    await later(500)
    expect(sent).toHaveLength(1)
    await later(200)
    expect(sent).toHaveLength(2)
  })

  it('sends the next change only after the one before it, so that the last one stays', async () => {
    const store = opened()
    way = new Promise((done) => {
      setTimeout(done, 3000)
    })
    store.dispatch(setBoards(costs))
    await later(20)
    store.dispatch(setBoards(team))
    await later(2900)
    expect(sent.map((body) => body['boards'])).toEqual([costs])
    await later(100)
    expect(sent.map((body) => body['boards'])).toEqual([costs, team])
    expect(kept['boards']).toEqual(team)
    expect(store.getState().workspace).toMatchObject({ prefs: { boards: team }, dirty: false, sync: 'idle' })
  })

  it('takes over what another window saved meanwhile', async () => {
    const store = opened()
    kept = { ...kept, boards: team }
    store.dispatch(toggleFavourite('acme/web'))
    await later()
    expect(store.getState().workspace.prefs).toMatchObject({ favourites: ['acme/web'], boards: team })
    expect(sent).toHaveLength(1)
  })

  it('marks what the server did not take, and sends it after a reload', async () => {
    isDown = true
    const store = opened()
    store.dispatch(setBoards(costs))
    await later(12_000)
    expect(store.getState().workspace.sync).toBe('error')
    const next = initialWorkspace()
    expect(next).toMatchObject({ prefs: { boards: costs }, dirty: true, hasNewBoards: true })
  })

  it('leaves no mark once it is saved', async () => {
    const store = opened()
    store.dispatch(setBoards(costs))
    expect(initialWorkspace().dirty).toBe(true)
    await later()
    expect(initialWorkspace()).toMatchObject({ prefs: { boards: costs }, dirty: false })
  })

  it('asks for nothing after an answer that changed nothing', async () => {
    const store = opened()
    store.dispatch(hydrate({ org: 'acme', favourites: [], updated_at: '2026-12-18T10:00:00Z' }))
    await later(3000)
    expect(sent).toEqual([])
  })
})
