import { describe, expect, it } from 'vite-plus/test'
import names from '../../../public/demo/dashboards.json'
import release from '../../../public/demo/dashboards/release-day.json'
import team from '../../../public/demo/dashboards/team-status.json'
import { panesOf } from '../../lib/board'
import { panelOf } from './known'
import { readShared, readSharedList, withoutShared, withShared, type SharedList } from './sharedApi'

const some: SharedList = {
  mayChange: true,
  all: [
    { id: 'costs', name: 'Costs', version: 2 },
    { id: 'team', name: 'Team', version: 7 },
  ],
}

describe('the shared dashboards of an answer', () => {
  it('are its names, and whether the reader may change them', () => {
    const list = [
      { id: 'team', name: 'Team', version: 7, updated_at: '2026-12-01T10:00:00Z' },
      { id: 3 },
      'x',
    ]
    expect(readSharedList({ can_share: true, list })).toEqual({
      mayChange: true,
      all: [{ id: 'team', name: 'Team', version: 7 }],
    })
  })

  it('are none, and may not be changed, for anything else', () => {
    for (const v of [null, undefined, 'x', [], {}, { can_share: 'yes', list: 3 }])
      expect(readSharedList(v)).toEqual({ mayChange: false, all: [] })
  })

  it('have panels, one of which can be hidden from the reader', () => {
    const root = { id: 'a', panel: 'cost', size: 1, hidden: true }
    expect(readShared({ id: 'team', name: 'Team', version: 7, root })).toEqual({
      id: 'team',
      name: 'Team',
      version: 7,
      root,
    })
    for (const v of [null, {}, { id: 'team', name: 'Team' }, { root }]) expect(readShared(v)).toBeNull()
  })
})

describe('the list after a change', () => {
  it('has every dashboard once, in the order of the names', () => {
    const more = withShared(some, { id: 'new', name: 'release', version: 1 })
    expect(more.all.map((b) => b.name)).toEqual(['Costs', 'release', 'Team'])
    const renamed = withShared(more, { id: 'costs', name: 'What it costs', version: 3 })
    expect(renamed.all.map((b) => b.id)).toEqual(['new', 'team', 'costs'])
    expect(renamed.mayChange).toBe(true)
  })

  it('is without the one that is gone', () => {
    expect(withoutShared(some, 'team').all.map((b) => b.id)).toEqual(['costs'])
    expect(withoutShared(some, 'other')).toEqual(some)
  })
})

describe('the shared dashboards of the sample data', () => {
  it('are the ones in the list, with panels that this version knows', () => {
    const read = [release, team].map(readShared)
    expect(readSharedList(names).all.map((b) => b.id)).toEqual(read.map((b) => b?.id))
    for (const b of read) {
      const panes = panesOf(b?.root ?? null)
      expect(panes.length).toBeGreaterThan(4)
      expect(panes.filter((p) => !panelOf(p.panel))).toEqual([])
    }
  })
})
