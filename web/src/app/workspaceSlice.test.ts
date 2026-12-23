import { describe, expect, it } from 'vite-plus/test'
import { emptyPreferences, type Preferences } from '../lib/workspace'
import {
  hydrate,
  initialWorkspace,
  selectFavourite,
  setBoards,
  setOrg,
  syncSaved,
  toggleFavourite,
  workspaceSlice,
  type WorkspaceState,
} from './workspaceSlice'

const reduce = workspaceSlice.reducer

const start = (): WorkspaceState => ({ ...initialWorkspace(), prefs: emptyPreferences() })

const server = (over: Partial<Preferences> = {}): Preferences => ({
  ...emptyPreferences(),
  updated_at: '2026-12-18T10:00:00Z',
  ...over,
})

describe('favourites', () => {
  it('toggle on and off and mark the document as changed', () => {
    let s = reduce(start(), toggleFavourite('acme/web'))
    expect(s.prefs.favourites).toEqual(['acme/web'])
    expect(s.dirty).toBe(true)
    expect(selectFavourite({ workspace: s }, 'ACME/WEB')).toBe(true)
    s = reduce(s, toggleFavourite('acme/web'))
    expect(s.prefs.favourites).toEqual([])
  })
})

describe('organization', () => {
  it('is remembered and marks the document as changed', () => {
    const s = reduce(start(), setOrg('zed'))
    expect(s.prefs.org).toBe('zed')
    expect(s.dirty).toBe(true)
  })

  it('changes nothing when it is the one already chosen', () => {
    const s = reduce(reduce(start(), setOrg('zed')), syncSaved({ rev: 1 }))
    const again = reduce(s, setOrg('zed'))
    expect(again.rev).toBe(s.rev)
    expect(again.dirty).toBe(false)
  })
})

describe('what the server says', () => {
  it('replaces the local copy while nothing is waiting to be saved', () => {
    const s = reduce(start(), hydrate(server({ org: 'acme', favourites: ['acme/web'] })))
    expect(s.prefs.favourites).toEqual(['acme/web'])
    expect(s.dirty).toBe(false)
  })

  it('never overwrites an edit that has not been saved yet', () => {
    const edited = reduce(start(), toggleFavourite('acme/api'))
    const s = reduce(edited, hydrate(server({ favourites: ['acme/web'] })))
    expect(s.prefs.favourites).toEqual(['acme/api'])
  })

  it('pushes the local copy up when the server has never stored one', () => {
    const local = { ...start(), prefs: { ...emptyPreferences(), favourites: ['acme/web'] } }
    const s = reduce(local, hydrate(emptyPreferences()))
    expect(s.prefs.favourites).toEqual(['acme/web'])
    expect(s.dirty).toBe(true)
  })

  it('stays clean when neither side has anything', () => {
    expect(reduce(start(), hydrate(emptyPreferences())).dirty).toBe(false)
  })
})

describe('saving', () => {
  it('stays dirty when the document changed again while the save was in flight', () => {
    let s = reduce(start(), toggleFavourite('acme/web'))
    const sent = s.rev
    s = reduce(s, toggleFavourite('acme/api'))
    s = reduce(s, syncSaved({ rev: sent, updatedAt: '2026-12-18T10:00:00Z' }))
    expect(s.dirty).toBe(true)
    expect(s.prefs.updated_at).toBe('2026-12-18T10:00:00Z')
  })

  it('is clean when nothing changed meanwhile', () => {
    let s = reduce(start(), toggleFavourite('acme/web'))
    s = reduce(s, syncSaved({ rev: s.rev }))
    expect(s.dirty).toBe(false)
    expect(s.sync).toBe('idle')
  })
})

describe('dashboards', () => {
  const boards = { open: 'default', list: [{ id: 'default', name: 'Dashboard' }] }

  it('are kept and mark the document as changed', () => {
    const s = reduce(start(), setBoards(boards))
    expect(s.prefs.boards).toEqual(boards)
    expect(s.dirty).toBe(true)
  })

  it('are not lost to an older answer of the server while they wait to be saved', () => {
    const s = reduce(reduce(start(), setBoards(boards)), hydrate(server({ org: 'acme' })))
    expect(s.prefs.boards).toEqual(boards)
  })
})
