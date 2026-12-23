import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import { createTransport } from '../../api/transport'
import { setTransport } from '../../api/api'
import { createStore, type AppStore } from '../../app/store'
import { drawn, placeholder, serveSamples, stopSamples } from '../../testing/samples'
import { pageOf, prsApi } from './api'
import { PrsTab } from './PrsTab'

const REPO = 'versatile-sh/vtc'
const all = (store: AppStore): string => drawn(<PrsTab repo={REPO} />, `/r/${REPO}/prs?state=all`, store)
const numbersIn = (html: string): string[] => [...html.matchAll(/>#(\d+)</g)].map(([, n]) => n ?? '')

describe('all pull requests of a repository', () => {
  beforeAll(serveSamples)
  afterAll(stopSamples)

  it('are the open ones as soon as they are known, and the closed ones once they are read', async () => {
    const store = createStore()
    const open = await store.dispatch(prsApi.endpoints.prsPage.initiate(pageOf(REPO, 'open')))
    const first = all(store)
    expect(numbersIn(first)).toHaveLength(open.data?.prs.length ?? 0)
    expect(first).toMatch(placeholder)

    const closed = await store.dispatch(prsApi.endpoints.prsPage.initiate(pageOf(REPO, 'closed')))
    const both = [...(open.data?.prs ?? []), ...(closed.data?.prs ?? [])].map((p) => `${p.number}`)
    const whole = all(store)
    expect(numbersIn(whole).toSorted()).toEqual(both.toSorted())
    expect(whole).not.toMatch(placeholder)
  })
})

describe('a page of closed pull requests', () => {
  afterAll(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
  })

  it('is half as long as one of open ones, so that GitHub answers it within about a second', async () => {
    const asked: string[] = []
    setTransport({
      mode: 'server',
      url: ({ params }) => `http://127.0.0.1/?${String(params?.state)}=${String(params?.limit)}`,
      stream: () => null,
    })
    vi.stubGlobal('fetch', async ({ url }: Request) => {
      asked.push(new URL(url).search)
      return Response.json({ prs: [], has_more: false })
    })
    const { dispatch } = createStore()
    await dispatch(prsApi.endpoints.prsPage.initiate(pageOf(REPO, 'open')))
    await dispatch(prsApi.endpoints.prsPage.initiate(pageOf(REPO, 'closed')))
    expect(asked).toEqual(['?open=100', '?closed=50'])
  })
})
