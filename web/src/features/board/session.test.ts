import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { atEdge, MAX_PANES, panesOf, type Node, type Pane } from '../../lib/board'

const pane = (id: string): Pane => ({ id, panel: 'cost', size: 1 })
const two = atEdge(pane('a'), 'right', pane('b'))
const board = { name: 'Costs', root: two }

let device = new Map<string, string>()

const opened = async () => {
  vi.resetModules()
  const session = await import('./session')
  session.showBoard('costs')
  return session
}

type Session = Awaited<ReturnType<typeof opened>>
let on: Session

const ids = (): string[] => panesOf(on.draftNow()?.root ?? null).map((p) => p.id)
const isChanged = (): boolean => {
  const draft = on.draftNow()
  return draft !== null && on.isChanged(draft)
}

beforeEach(async () => {
  device = new Map()
  vi.stubGlobal('localStorage', {
    getItem: (key: string) => device.get(key) ?? null,
    setItem: (key: string, value: string) => device.set(key, value),
    removeItem: (key: string) => device.delete(key),
  })
  on = await opened()
  on.startEditing('costs', board)
})
afterEach(() => vi.unstubAllGlobals())

describe('a dashboard that is edited', () => {
  it('changes and says what became of it', () => {
    on.redraft(
      (root) => atEdge(root, 'left', pane('c')),
      (after, before) => `${panesOf(before).length} then ${panesOf(after).length}`,
    )
    expect(ids()).toEqual(['c', 'a', 'b'])
    expect(on.draftNow()?.said).toBe('2 then 3')
  })

  it('goes back one change at a time, and no further than how it began', () => {
    on.redraft((root) => atEdge(root, 'left', pane('c')))
    on.redraft((root) => atEdge(root, 'left', pane('d')))
    on.undoDraft()
    expect(ids()).toEqual(['c', 'a', 'b'])
    on.undoDraft()
    on.undoDraft()
    expect(on.draftNow()?.root).toBe(two)
  })

  it('keeps no step for a change that changed nothing', () => {
    on.redraft((root) => root)
    expect(on.draftNow()?.past).toEqual([])
  })

  it('may lose its last panel and gets a new one after that', () => {
    on.redraft(() => null)
    expect(on.draftNow()?.root).toBeNull()
    on.replaceDraft(() => pane('z'))
    expect(ids()).toEqual(['z'])
    on.undoDraft()
    expect(on.draftNow()?.root).toBeNull()
  })

  it('refuses one panel too many and says so', () => {
    let full: Node = pane('p0')
    for (let i = 1; i < MAX_PANES; i += 1) full = atEdge(full, i % 2 ? 'right' : 'bottom', pane(`p${i}`))
    on.replaceDraft(() => atEdge(full, 'left', pane('one-more')))
    expect(on.draftNow()?.root).toBe(two)
    expect(on.draftNow()?.said).not.toBe('')
  })

  it('remembers whether its gallery is open', () => {
    on.showGallery(true)
    expect(on.draftNow()?.isAdding).toBe(true)
  })

  it('has something to lose only while it differs from how it began', () => {
    expect(isChanged()).toBe(false)
    on.redraft((root) => atEdge(root, 'left', pane('c')))
    expect(isChanged()).toBe(true)
    on.undoDraft()
    expect(isChanged()).toBe(false)
  })

  it('is gone when the editing stops', () => {
    on.stopEditing('costs')
    expect(on.draftNow()).toBeNull()
    on.undoDraft()
    expect(on.draftNow()).toBeNull()
  })
})

describe('two dashboards that are edited', () => {
  it('keep their changes apart, whichever is on screen', () => {
    on.startEditing('release', { name: 'Release', root: pane('r') })
    on.redraft((root) => atEdge(root, 'left', pane('c')))
    on.showBoard('release')
    expect(ids()).toEqual(['r'])
    on.redraft((root) => atEdge(root, 'right', pane('s')))
    on.showBoard('costs')
    expect(ids()).toEqual(['c', 'a', 'b'])
  })

  it('are not changed while none of them is on screen', () => {
    on.showBoard(null)
    on.redraft(() => null)
    expect(on.draftNow()).toBeNull()
    on.showBoard('costs')
    expect(on.draftNow()?.root).toBe(two)
  })
})

describe('leaving the page while a dashboard is edited', () => {
  it('loses no change', async () => {
    on.redraft((root) => atEdge(root, 'left', pane('c')))
    on = await opened()
    expect(ids()).toEqual(['c', 'a', 'b'])
    expect(isChanged()).toBe(true)
    expect(on.draftNow()?.said).toBe('Your changes to Costs are here, and not saved yet')
  })

  it('keeps a new one with its name, also while it is empty', async () => {
    on.showBoard('release')
    on.startEditing('release', { name: 'Release', root: null, before: 'costs' })
    on = await opened()
    on.showBoard('release')
    expect(on.draftNow()).toMatchObject({ name: 'Release', root: null, from: null, before: 'costs' })
  })

  it('keeps a copy that nobody saved yet, which has nothing to lose before it is changed', async () => {
    on.showBoard('copy')
    on.startEditing('copy', { name: 'Copy of Costs', root: two, before: 'shared.costs' })
    on = await opened()
    on.showBoard('copy')
    expect(ids()).toEqual(['a', 'b'])
    expect(isChanged()).toBe(false)
  })

  it('keeps which version of a dashboard for everybody it began from', async () => {
    on.showBoard('shared.costs')
    on.startEditing('shared.costs', { ...board, version: 7 })
    expect(on.draftNow()?.said).toBe('Costs can be edited now, and everybody sees what you save')
    on.redraft((root) => atEdge(root, 'left', pane('c')))
    on.renameDraft('shared.costs', 'All costs', 8)
    on = await opened()
    on.showBoard('shared.costs')
    expect(on.draftNow()).toMatchObject({ name: 'All costs', version: 8 })
    expect(isChanged()).toBe(true)
  })

  it('leaves nothing behind when nothing changed, or when it was saved or given up', async () => {
    expect(device.size).toBe(0)
    on.redraft((root) => atEdge(root, 'left', pane('c')))
    expect(device.size).toBe(1)
    on.stopEditing('costs')
    expect(device.size).toBe(0)
    on = await opened()
    expect(on.draftNow()).toBeNull()
  })

  it('does not take away what another window keeps', async () => {
    on.redraft((root) => atEdge(root, 'left', pane('c')))
    const other = await opened()
    other.startEditing('release', { name: 'Release', root: null, before: 'costs' })
    on.stopEditing('costs')
    on = await opened()
    expect(on.draftNow()).toBeNull()
    on.showBoard('release')
    expect(on.draftNow()?.name).toBe('Release')
  })
})

describe('the drafts of a stored value', () => {
  it('leave out what cannot be read', () => {
    expect(on.readDrafts(null)).toEqual({})
    expect(on.readDrafts({ a: 3, b: { root: two } })).toEqual({})
    expect(on.readDrafts({ a: { name: 'A', from: 'x', root: 7 } })['a']).toMatchObject({
      from: null,
      root: null,
    })
  })
})
