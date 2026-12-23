import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { place } from '../../app/address'
import { openBrowser } from '../../app/address.fixture'
import { ConfigProvider } from '../../app/config'
import { ShownPlaceProvider } from '../../app/route'
import { createStore } from '../../app/store'
import { setBoards } from '../../app/workspaceSlice'
import { BoardList } from './BoardList'
import { sharedBoard, sharedBoards } from './sharedApi'

const root = { id: 'a', panel: 'cost', size: 1 }
const team = { id: 'team', name: 'Team', version: 7, root }
const mine = { open: 'costs', list: [{ id: 'costs', name: 'Costs', root }] }

const copies = ['Copy link', 'Copy as configuration']

type On = { isShared: boolean; mayShare: boolean; all?: (typeof team)[] }

const listAt = async (address: string, { isShared, mayShare, all = [team] }: On) => {
  openBrowser(address)
  const store = createStore()
  store.dispatch(setBoards(mine))
  vi.stubGlobal('fetch', async ({ url }: Request) =>
    Response.json(url.endsWith('/dashboards') ? { can_share: mayShare, list: all } : team),
  )
  if (isShared)
    await Promise.all([store.dispatch(sharedBoards.initiate()), store.dispatch(sharedBoard.initiate('team'))])
  const html = renderToStaticMarkup(
    <Provider store={store}>
      <ConfigProvider value={{ mode: 'server', repos: [], shared_dashboards: isShared }}>
        <ShownPlaceProvider value={place()}>
          <BoardList panels={[]} close={vi.fn()} />
        </ShownPlaceProvider>
      </ConfigProvider>
    </Provider>,
  )
  const texts = (at: RegExp): string[] => [...html.matchAll(at)].map(([, text = '']) => text)
  return {
    html,
    groups: texts(/role="group" aria-label="([^"]+)"/g),
    acts: texts(/<button[^>]*role="menuitem"[^>]*>.*?menu-item-label truncate">([^<]+)</g),
    entries: texts(/<a[^>]*role="menuitem"[^>]*>.*?menu-item-label truncate">([^<]+)</g),
  }
}

beforeEach(() =>
  setTransport({ ...createTransport('server'), url: ({ path }) => `http://127.0.0.1/api/${path}` }),
)
afterEach(() => {
  vi.unstubAllGlobals()
  setTransport(createTransport('demo'))
})

describe('the list of the dashboards', () => {
  it('has no word about sharing where there is nobody to share with', async () => {
    const seen = await listAt('/?tab=dashboard&board=costs', { isShared: false, mayShare: false })
    expect(seen.entries).toEqual(['Dashboard', 'Costs'])
    expect(seen.acts).toEqual(['New dashboard', 'Duplicate', 'Rename', ...copies, 'Delete'])
    expect(seen.groups).toEqual([])
    expect(seen.html.toLowerCase()).not.toContain('shar')
  })

  it('says which ones are the reader’s own and which ones everybody sees', async () => {
    const seen = await listAt('/?tab=dashboard&board=costs', { isShared: true, mayShare: true })
    expect(seen.entries).toEqual(['Dashboard', 'Costs', 'Team'])
    expect(seen.groups).toEqual(['Mine', 'Shared with everybody'])
    expect(seen.acts).toEqual([
      'New dashboard',
      'Duplicate',
      'Rename',
      'Share with everybody',
      ...copies,
      'Delete',
    ])
  })

  it('offers what may be done with a shared one', async () => {
    const at = '/?tab=dashboard&board=shared.team'
    const mayShare = await listAt(at, { isShared: true, mayShare: true })
    expect(mayShare.acts).toEqual([
      'New dashboard',
      'Copy to mine',
      'Rename',
      'Stop sharing',
      ...copies,
      'Delete',
    ])
    const reader = await listAt(at, { isShared: true, mayShare: false })
    expect(reader.acts).toEqual(['New dashboard', 'Copy to mine', ...copies])
  })

  it('has one that came with a link at its start, to keep but not to change', async () => {
    const at = '/?tab=dashboard&layout=r2*500*cost*500*wait&title=Sent'
    const alone = await listAt(at, { isShared: false, mayShare: false })
    expect(alone.entries).toEqual(['Sent', 'Dashboard', 'Costs'])
    expect(alone.acts).toEqual(['New dashboard', 'Copy to mine', ...copies])
    expect(alone.html).toContain('from a link')
    const among = await listAt(at, { isShared: true, mayShare: true })
    expect(among.entries).toEqual(['Sent', 'Dashboard', 'Costs', 'Team'])
    expect(among.acts).toEqual(['New dashboard', 'Copy to mine', 'Share with everybody', ...copies])
  })

  it('can be searched once it is long', async () => {
    const all = Array.from({ length: 9 }, (_, i) => ({ ...team, id: `team-${i}`, name: `Team ${i}` }))
    const long = await listAt('/?tab=dashboard', { isShared: true, mayShare: false, all })
    expect(long.html).toContain('type="search"')
    const short = await listAt('/?tab=dashboard', { isShared: true, mayShare: false })
    expect(short.html).not.toContain('type="search"')
  })
})
