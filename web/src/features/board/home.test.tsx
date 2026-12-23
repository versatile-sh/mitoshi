import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { place } from '../../app/address'
import { openBrowser } from '../../app/address.fixture'
import { ConfigProvider } from '../../app/config'
import { codeOf } from '../../app/pages'
import { parseRoute, ShownPlaceProvider } from '../../app/route'
import { createStore } from '../../app/store'
import { setBoards } from '../../app/workspaceSlice'
import { atEdge, folded, panesOf, readBoard, type Node, type Pane } from '../../lib/board'
import type { PanelSpec } from '../overview/types'
import { useHomeBoards, type HomeBoards } from './home'
import { redraft, showBoard, stopEditing } from './session'
import { sharedBoard, sharedBoards } from './sharedApi'

type Kept = { id: string; name: string; version: number; root: Node }

const pane = (id: string, more: Partial<Pane> = {}): Pane => ({ id, panel: 'cost', size: 1, ...more })
const secret = pane('secret', { hidden: true })
const team: Kept = { id: 'team', name: 'Team', version: 7, root: atEdge(pane('a'), 'right', secret) }
const mine = { id: 'costs', name: 'Costs', root: pane('c') }

let boards = new Map<string, Kept>()
let mayShare = true
let sent: string[] = []

const refused = (status: number, detail: string) =>
  Response.json({ title: 'No', status, detail, code: 'x' }, { status })

const answer = async (r: Request): Promise<Response> => {
  const { pathname } = new URL(r.url)
  const id = pathname.split('/')[3]
  sent.push(`${r.method} ${pathname}`)
  if (id === undefined) return Response.json({ can_share: mayShare, list: [...boards.values()] })
  const have = boards.get(id)
  if (r.method === 'GET') return have ? Response.json(have) : refused(404, 'none')
  const body = JSON.parse(await r.text())
  if (!mayShare || (r.method === 'DELETE' && !have)) return refused(404, 'none')
  if ((have?.version ?? 0) !== body.version) return refused(409, 'somebody changed it')
  const unknown = readBoard(body.root)
  if (panesOf(unknown).some((p) => p.hidden && !panesOf(have?.root ?? null).some((q) => q.id === p.id)))
    return refused(422, 'a hidden panel nobody knows')
  if (r.method === 'DELETE') {
    boards.delete(id)
    return new Response(null, { status: 204 })
  }
  const next = { id, name: body.name, root: body.root, version: body.version + 1 }
  boards.set(id, next)
  return Response.json(next)
}

const byOther = (change: (had: Kept) => Kept | null): void => {
  const next = change(boards.get('team') ?? team)
  if (next) boards.set('team', { ...next, version: next.version + 1 })
  else boards.delete('team')
}

type On = { isShared?: boolean; panels?: readonly PanelSpec[] }

const openedAt = async (address: string, { isShared = true, panels = [] }: On = {}) => {
  const browser = openBrowser(address)
  const store = createStore()
  store.dispatch(setBoards({ open: 'costs', list: [mine] }))
  const config = { mode: 'server' as const, repos: [], shared_dashboards: isShared }
  const home = (): HomeBoards => {
    let seen: HomeBoards | undefined
    const Probe = () => {
      seen = useHomeBoards(panels)
      return null
    }
    renderToStaticMarkup(
      <Provider store={store}>
        <ConfigProvider value={config}>
          <ShownPlaceProvider value={place()}>
            <Probe />
          </ShownPlaceProvider>
        </ConfigProvider>
      </Provider>,
    )
    if (!seen) throw new Error('the hook did not run')
    showBoard(seen.id)
    return seen
  }
  if (isShared)
    await Promise.all([store.dispatch(sharedBoards.initiate()), store.dispatch(sharedBoard.initiate('team'))])
  sent = []
  return { home, bar: browser.bar, back: browser.back }
}

const HOME = '/?tab=dashboard'
const SHARED = `${HOME}&board=shared.team`

const idsOf = (n: Node | null | undefined): string[] => panesOf(n ?? null).map((p) => p.id)
const names = (all: HomeBoards['mine']): string[] => all.map((b) => b.name)
const addOne = (): void => redraft((root) => atEdge(root, 'left', pane('new')))

beforeEach(() => {
  boards = new Map([['team', team]])
  mayShare = true
  setTransport({ ...createTransport('server'), url: ({ path }) => `http://127.0.0.1/api/${path}` })
  vi.stubGlobal('fetch', answer)
  for (const part of codeOf(parseRoute(HOME))) vi.spyOn(part, 'isWarm').mockReturnValue(true)
})

afterEach(() => {
  for (const id of [
    'default',
    'costs',
    'costs-of-ana',
    'team',
    'copy-of-team',
    'shared.team',
    'shared.costs',
  ])
    stopEditing(id)
  showBoard(null)
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  setTransport(createTransport('demo'))
})

describe('the dashboards that everybody sees', () => {
  it('stand beside those of the reader, and open by their address', async () => {
    const { home } = await openedAt(SHARED)
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs'])
    expect(names(home().shared)).toEqual(['Team'])
    expect(home()).toMatchObject({ id: 'shared.team', name: 'Team', presence: 'there', isShared: true })
    expect(idsOf(home().root)).toEqual(['a', 'secret'])
  })

  it('are not asked for, nor spoken of, on a server without accounts', async () => {
    const { home } = await openedAt(SHARED, { isShared: false })
    expect(home()).toMatchObject({ presence: 'gone', shared: [], mayShare: false, isLost: false })
    expect(sent).toEqual([])
  })

  it('say that one is gone, that the server did not answer, or that it is on its way', async () => {
    const { home } = await openedAt('/?tab=dashboard&board=shared.other')
    expect(home().presence).toBe('waiting')
    boards.clear()
    expect((await openedAt(SHARED)).home().presence).toBe('gone')
    vi.stubGlobal('fetch', async () => refused(500, 'broken'))
    expect((await openedAt(SHARED)).home()).toMatchObject({ presence: 'failed', isLost: true })
  })

  it('are never asked for with an address that is no id', async () => {
    const { home } = await openedAt('/?tab=dashboard&board=shared.../../config')
    expect(home().presence).toBe('gone')
  })
})

describe('changing a dashboard that everybody sees', () => {
  it('is saved for everybody, with the panels that this reader may not see', async () => {
    const { home } = await openedAt(SHARED)
    expect(home().mayEdit).toBe(true)
    home().edit(false)
    addOne()
    expect(await home().save()).toBeNull()
    expect(idsOf(boards.get('team')?.root)).toEqual(['new', 'a', 'secret'])
    expect(panesOf(boards.get('team')?.root ?? null).at(-1)?.hidden).toBe(true)
    expect(home()).toMatchObject({ draft: null, name: 'Team' })
    expect(idsOf(home().root)).toEqual(['new', 'a', 'secret'])
    expect(sent).toEqual(['PUT /api/dashboards/team'])
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs'])
  })

  it('sends nothing when nothing changed, also when somebody else changed it', async () => {
    const { home } = await openedAt(SHARED)
    home().edit(false)
    expect(await home().save()).toBeNull()
    expect(home().draft).toBeNull()
    expect(sent).toEqual([])
  })

  it('never writes over what somebody else saved, unless that is what is wanted', async () => {
    const { home } = await openedAt(SHARED)
    home().edit(false)
    addOne()
    byOther((had) => ({ ...had, root: pane('theirs') }))
    expect((await home().save())?.why).toBe('changed')
    expect(idsOf(boards.get('team')?.root)).toEqual(['theirs'])
    expect(idsOf(home().draft?.root)).toEqual(['new', 'a', 'secret'])
    expect(await home().save(true)).toBeNull()
    expect(idsOf(boards.get('team')?.root)).toEqual(['new', 'a'])
    expect(home().draft).toBeNull()
  })

  it('keeps a hidden panel in place of theirs, for as long as theirs has it', async () => {
    const { home } = await openedAt(SHARED)
    home().edit(false)
    addOne()
    byOther((had) => ({ ...had, name: 'Whole team' }))
    expect((await home().save())?.why).toBe('changed')
    expect(await home().save(true)).toBeNull()
    expect(boards.get('team')?.name).toBe('Whole team')
    expect(idsOf(boards.get('team')?.root)).toEqual(['new', 'a', 'secret'])
  })

  it('can go on as a copy of one’s own instead, without the panels that are hidden', async () => {
    const { home, bar } = await openedAt(SHARED)
    home().edit(false)
    addOne()
    byOther((had) => ({ ...had, name: 'Whole team' }))
    await home().save()
    home().keepAsCopy()
    expect(bar()).toBe('/?tab=dashboard&board=whole-team')
    expect(home()).toMatchObject({ name: 'Whole team', isShared: false, draft: null })
    expect(idsOf(home().root)).toEqual(['new', 'a'])
    expect(idsOf(boards.get('team')?.root)).toEqual(['a', 'secret'])
  })

  it('can share it again when somebody deleted it meanwhile', async () => {
    const { home } = await openedAt(SHARED)
    home().edit(false)
    addOne()
    byOther(() => null)
    expect((await home().save())?.why).toBe('gone')
    expect(home()).toMatchObject({ presence: 'there', name: 'Team' })
    expect(names(home().shared)).toEqual(['Team'])
    expect(await home().save(true)).toBeNull()
    expect(idsOf(boards.get('team')?.root)).toEqual(['new', 'a'])
  })

  it('has another name at once, and what is not saved yet goes on from there', async () => {
    const { home } = await openedAt(SHARED)
    home().edit(false)
    addOne()
    expect(await home().rename('Everybody')).toBeNull()
    expect(boards.get('team')).toMatchObject({ name: 'Everybody', root: team.root })
    expect(home().name).toBe('Everybody')
    expect(await home().save()).toBeNull()
    expect(boards.get('team')).toMatchObject({ name: 'Everybody', version: 9 })
    expect(idsOf(boards.get('team')?.root)).toEqual(['new', 'a', 'secret'])
  })
})

describe('a reader who may not change what everybody sees', () => {
  it('edits a copy, and Cancel goes back to the shared one', async () => {
    mayShare = false
    const { home, bar } = await openedAt(SHARED)
    expect(home()).toMatchObject({ mayEdit: false, mayShare: false })
    home().edit(false)
    expect(bar()).toBe('/?tab=dashboard&board=copy-of-team')
    expect(idsOf(home().draft?.root)).toEqual(['a'])
    home().giveUp()
    expect(bar()).toBe(SHARED)
    expect(home()).toMatchObject({ id: 'shared.team', draft: null })
    expect(sent).toEqual([])
  })

  it('keeps the copy with Save', async () => {
    mayShare = false
    const { home } = await openedAt(SHARED)
    home().edit(false)
    expect(home()).toMatchObject({ name: 'Copy of Team', isShared: false })
    addOne()
    expect(await home().save()).toBeNull()
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs', 'Copy of Team'])
    expect(idsOf(home().root)).toEqual(['new', 'a'])
  })
})

describe('sharing a dashboard with everybody', () => {
  it('moves it from the reader to everybody', async () => {
    const { home, bar } = await openedAt('/?tab=dashboard&board=costs')
    expect(await home().share('Costs')).toBeNull()
    expect(bar()).toBe('/?tab=dashboard&board=shared.costs')
    expect(boards.get('costs')).toMatchObject({ name: 'Costs', version: 1, root: mine.root })
    expect(names(home().mine)).toEqual(['Dashboard'])
    expect(names(home().shared)).toEqual(['Costs', 'Team'])
    expect(home()).toMatchObject({ id: 'shared.costs', presence: 'there' })
  })

  it('leaves the default one where it is', async () => {
    const { home, bar } = await openedAt('/?tab=dashboard&board=default')
    expect(await home().share('Whole team')).toBeNull()
    expect(bar()).toBe('/?tab=dashboard&board=shared.whole-team')
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs'])
    expect(idsOf(boards.get('whole-team')?.root).length).toBeGreaterThan(3)
  })

  it('loses nothing when the server refuses', async () => {
    const { home, bar } = await openedAt('/?tab=dashboard&board=costs')
    mayShare = false
    expect(await home().share('Costs')).toMatchObject({ why: 'refused' })
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs'])
    expect(bar()).toBe('/?tab=dashboard&board=costs')
  })

  it('can end: the dashboard is then the reader’s own', async () => {
    const { home, bar } = await openedAt(SHARED)
    expect(await home().unshare()).toBeNull()
    expect(boards.has('team')).toBe(false)
    expect(bar()).toBe('/?tab=dashboard&board=team')
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs', 'Team'])
    expect(idsOf(home().root)).toEqual(['a'])
    expect(home().shared).toEqual([])
  })
})

describe('deleting a dashboard that everybody sees', () => {
  it('opens the default one', async () => {
    const { home, bar } = await openedAt(SHARED)
    expect(await home().remove()).toBeNull()
    expect(boards.has('team')).toBe(false)
    expect(bar()).toBe('/?tab=dashboard&board=default')
    expect(home().shared).toEqual([])
  })

  it('does not take away what somebody changed a moment ago', async () => {
    const { home, bar } = await openedAt(SHARED)
    byOther((had) => ({ ...had, root: pane('theirs') }))
    expect((await home().remove())?.why).toBe('changed')
    expect(bar()).toBe(SHARED)
    expect(idsOf(home().root)).toEqual(['theirs'])
  })

  it('is done when somebody else was first', async () => {
    const { home, bar } = await openedAt(SHARED)
    boards.clear()
    expect(await home().remove()).toBeNull()
    expect(bar()).toBe('/?tab=dashboard&board=default')
  })
})

const LINK = '/?tab=dashboard&layout=r2*500*cost*500*wait&title=Costs+of+Ana'
const panelsOf = (n: Node | null | undefined): string[] => panesOf(n ?? null).map((p) => p.panel)

describe('a dashboard that came with a link', () => {
  it('is there to look at, and stands nowhere among the stored ones', async () => {
    const { home } = await openedAt(LINK)
    expect(home()).toMatchObject({ name: 'Costs of Ana', presence: 'there', mayEdit: false, draft: null })
    expect(home().linked?.name).toBe('Costs of Ana')
    expect(panelsOf(home().root)).toEqual(['cost', 'wait'])
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs'])
    expect(names(home().shared)).toEqual(['Team'])
    expect(sent).toEqual([])
  })

  it('is edited as a copy, and Cancel goes back to the link', async () => {
    const { home, bar } = await openedAt(LINK)
    home().edit(false)
    expect(bar()).toBe('/?tab=dashboard&board=costs-of-ana')
    expect(home()).toMatchObject({ name: 'Costs of Ana', linked: null, mayEdit: true })
    expect(panelsOf(home().draft?.root)).toEqual(['cost', 'wait'])
    home().giveUp()
    expect(bar()).toBe(LINK)
    expect(home()).toMatchObject({ presence: 'there', draft: null })
  })

  it('stays behind its link when everybody gets a copy of it', async () => {
    const { home, bar, back } = await openedAt(LINK)
    expect(await home().share('Costs')).toBeNull()
    expect(bar()).toBe('/?tab=dashboard&board=shared.costs')
    expect(panelsOf(boards.get('costs')?.root)).toEqual(['cost', 'wait'])
    back()
    expect(home().linked?.name).toBe('Costs of Ana')
  })

  it('can be kept as one of the reader’s own', async () => {
    const { home, bar } = await openedAt(LINK)
    home().copy('Kept')
    expect(bar()).toBe('/?tab=dashboard&board=kept')
    expect(names(home().mine)).toEqual(['Dashboard', 'Costs', 'Kept'])
    expect(panelsOf(home().root)).toEqual(['cost', 'wait'])
  })

  it('stays as it was arranged here until another link is opened', async () => {
    const first = (await openedAt(LINK)).home
    first().change((root) => folded(root, 'cost-1', true))
    expect(panesOf(first().root)[0]?.folded).toBe(true)
    const other = (await openedAt('/?tab=dashboard&layout=r2*500*cost*500*duration')).home
    expect(other()).toMatchObject({ name: 'From a link' })
    expect(panesOf(other().root)[0]?.folded).toBeUndefined()
    other().change((root) => folded(root, 'duration-1', true))
    expect(panesOf((await openedAt(LINK)).home().root)[0]?.folded).toBeUndefined()
  })

  it('is not there when its link is broken', async () => {
    const { home } = await openedAt('/?tab=dashboard&layout=oops!')
    expect(home()).toMatchObject({ presence: 'gone', isAsked: true })
  })
})

describe('a panel of the operator about a repository that the reader may not see', () => {
  const panels: PanelSpec[] = [
    { id: 'a', type: 'cost', span: 6 },
    { id: 'secret', type: 'cost', span: 6, hidden: true },
  ]

  it('keeps its place, and is in nothing that the reader copies or keeps', async () => {
    const { home } = await openedAt('/?tab=dashboard&board=default', { panels })
    expect(idsOf(home().root)).toEqual(['a', 'secret'])
    expect(idsOf(home().shown)).toEqual(['a'])
    home().edit(false)
    expect(idsOf(home().draft?.root)).toEqual(['a', 'secret'])
    addOne()
    expect(await home().save()).toBeNull()
    expect(idsOf(home().root)).toEqual(['new', 'a'])
  })
})
