import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { createStore } from '../../app/store'
import { followApi } from './api'
import { noticeStore } from './notices'
import { readFollow } from './read'

const FULL = 'You follow 20 runs that still go on, which is the most.'

const row = { repo: 'o/a', id: 7, workflow: 'ci', title: 'fix: the thing', status: 'in_progress' }

const run = readFollow(row)

const said = () => noticeStore.get().map((n) => n.refusal)

let followed: unknown[] = []

const opened = async (rows: unknown[]) => {
  followed = rows
  const store = createStore()
  await store.dispatch(followApi.endpoints.follows.initiate())
  return store
}
const listed = (store: ReturnType<typeof createStore>): number[] =>
  (followApi.endpoints.follows.select()(store.getState()).data?.follows ?? []).map((f) => f.id)

describe('a follow that the server refuses', () => {
  beforeEach(() => {
    noticeStore.set([])
    setTransport({ mode: 'server', url: ({ path }) => `http://127.0.0.1/${path}`, stream: () => null })
    vi.stubGlobal('location', { pathname: '/', hash: '', search: '' })
    vi.stubGlobal('fetch', async (r: Request) =>
      r.method === 'GET'
        ? Response.json({ follows: followed })
        : Response.json({ code: 'conflict', title: 'Conflict', detail: FULL }, { status: 409 }),
    )
  })
  afterEach(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
  })

  it('leaves the menu as it was and says why', async () => {
    const store = await opened([])
    if (run) await store.dispatch(followApi.endpoints.follow.initiate(run))
    expect(listed(store)).toEqual([])
    expect(said()).toEqual([{ what: 'Could not follow this run', why: FULL }])
  })
  it('says that the run is still followed when it cannot be let go', async () => {
    const store = await opened([row])
    await store.dispatch(followApi.endpoints.unfollow.initiate({ repo: 'o/a', id: 7 }))
    expect(listed(store)).toEqual([7])
    expect(said()).toEqual([{ what: 'Still following this run', why: FULL }])
  })
  it('says that nothing changed when a sink cannot be chosen', async () => {
    const store = await opened([row])
    if (run) await store.dispatch(followApi.endpoints.follow.initiate({ ...run, sinks: ['team'] }))
    expect(followApi.endpoints.follows.select()(store.getState()).data?.follows[0]?.sinks).toEqual([])
    expect(said()).toEqual([{ what: 'Nothing was changed', why: FULL }])
  })
})
