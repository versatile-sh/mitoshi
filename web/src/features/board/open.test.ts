import { describe, expect, it } from 'vite-plus/test'
import { routeOf } from '../../app/route'
import {
  asLinked,
  asShared,
  boardPlace,
  boardToOpen,
  isBoardId,
  keptAs,
  linkedOf,
  readLast,
  sharedIdOf,
  STANDARD,
} from './open'

const saved = {
  open: 'costs',
  list: [
    { id: 'costs', name: 'Costs', root: {} },
    { id: 'release', name: 'Release week', root: {} },
  ],
}

describe('the dashboard to show', () => {
  it('is the one the address asks for', () => {
    expect(boardToOpen(saved, 'release', { id: 'costs' })).toEqual({ id: 'release', name: 'Release week' })
    expect(boardToOpen(saved, STANDARD, { id: 'costs' })).toEqual({ id: STANDARD, name: 'Dashboard' })
  })

  it('is the one that was open last when the address asks for none', () => {
    expect(boardToOpen(saved, undefined, { id: 'release' }).id).toBe('release')
    expect(boardToOpen(saved, undefined, { id: STANDARD }).id).toBe(STANDARD)
  })

  it('is the one that was saved last in a browser that has opened none', () => {
    expect(boardToOpen(saved, undefined, null).id).toBe('costs')
  })

  it('is the standard one when the last one is gone', () => {
    expect(boardToOpen({ list: [] }, undefined, { id: 'release' }).id).toBe(STANDARD)
    expect(boardToOpen(undefined, undefined, null)).toEqual({ id: STANDARD, name: 'Dashboard' })
  })

  it('stays the one the address asks for when there is none like it, so that the page can say so', () => {
    expect(boardToOpen(saved, 'gone', { id: 'costs' })).toEqual({ id: 'gone', name: 'Dashboard' })
  })

  it('can be one that nobody saved yet, with the name it was given', () => {
    const before = { id: 'new-one', name: 'New one' }
    expect(boardToOpen(saved, undefined, before)).toEqual({ id: 'new-one', name: 'New one' })
    expect(boardToOpen(saved, 'new-one', before)).toEqual({ id: 'new-one', name: 'New one' })
  })

  it('can be one that everybody sees, with the name it had here', () => {
    const before = { id: 'shared.release', name: 'Release of the team' }
    expect(boardToOpen(saved, undefined, before)).toEqual(before)
    expect(boardToOpen(saved, 'shared.release', before)).toEqual(before)
    expect(boardToOpen(saved, 'shared.release', null)).toEqual({ id: 'shared.release', name: 'Dashboard' })
  })

  it('is never taken from something that is no list of dashboards', () => {
    for (const v of [null, 'x', 3, { list: 'x' }, { list: [3, { id: 1 }] }])
      expect(boardToOpen(v, undefined, { id: 'costs' }).id).toBe(STANDARD)
  })
})

describe('the memory of the last one', () => {
  it('is read as it was written, and nothing else is taken for one', () => {
    expect(readLast('{"id":"costs"}')).toEqual({ id: 'costs' })
    expect(readLast('{"id":"costs","name":"Costs"}')).toEqual({ id: 'costs', name: 'Costs' })
    for (const text of [null, '', 'costs', '3', '{"id":3}', '[]']) expect(readLast(text)).toBeNull()
  })
})

describe('a dashboard that everybody sees', () => {
  it('has an id that no dashboard of a person can have', () => {
    expect(asShared('release')).toBe('shared.release')
    expect(sharedIdOf('shared.release')).toBe('release')
    expect(sharedIdOf('release')).toBeNull()
    expect(sharedIdOf('shared')).toBeNull()
  })
})

describe('a dashboard that stands in an address', () => {
  const linked = { layout: 'r2*500*cost*500*wait*_*acme*web', name: 'Costs / waits' }

  it('has an id with all of it, which no stored dashboard can have', () => {
    expect(linkedOf(asLinked(linked))).toEqual(linked)
    expect(linkedOf(asLinked({ ...linked, name: '' }))).toEqual({ ...linked, name: '' })
    expect(isBoardId(asLinked(linked))).toBe(false)
    expect(sharedIdOf(asLinked(linked))).toBeNull()
    for (const id of ['link', STANDARD, 'shared.link']) expect(linkedOf(id)).toBeNull()
  })

  it('has a place, which the page reads back', () => {
    expect(routeOf(boardPlace(asLinked(linked)))).toEqual({
      name: 'overview',
      tab: 'dashboard',
      layout: linked.layout,
      title: linked.name,
    })
  })

  it('leaves no more than one of its kind behind in this browser', () => {
    expect(keptAs(asLinked(linked))).toBe(keptAs(asLinked({ layout: 'cost', name: '' })))
    expect(keptAs('costs')).toBe('costs')
  })
})

describe('the place of a dashboard', () => {
  it('has its id, which the page reads back', () => {
    expect(boardPlace('release')).toBe('/?tab=dashboard&board=release')
    expect(routeOf(boardPlace('release'))).toEqual({ name: 'overview', tab: 'dashboard', board: 'release' })
  })
})
