import { describe, expect, it } from 'vite-plus/test'
import type { Node } from '../../lib/board'
import { boardIdFor, readBoards, STANDARD, withBoard, withoutBoard, type Boards } from './boards'

const root: Node = { id: 'cost-1', panel: 'cost', size: 1 }
const board = (id: string, name = id) => ({ id, name, root })
const some: Boards = { open: 'team', list: [board('team', 'Team'), board('release', 'Release')] }

describe('reading the dashboards of a person', () => {
  it('gives back what was stored', () => {
    expect(readBoards(JSON.parse(JSON.stringify(some)))).toEqual(some)
  })

  it('is no dashboard for anything else', () => {
    for (const v of [undefined, null, 'x', [], {}, { list: 3 }])
      expect(readBoards(v)).toEqual({ open: STANDARD, list: [] })
  })

  it('leaves out what cannot be read, and opens the standard one when the open one is gone', () => {
    expect(readBoards({ open: 'b', list: [board('a'), { id: 'b', name: 'B', root: 3 }, 7] })).toEqual({
      open: STANDARD,
      list: [board('a')],
    })
  })
})

describe('changing the dashboards', () => {
  it('puts a new one at the end and a changed one in its place, and opens it', () => {
    expect(withBoard(some, board('new', 'New')).list.map((b) => b.id)).toEqual(['team', 'release', 'new'])
    const renamed = withBoard(some, board('team', 'Web team'))
    expect(renamed.list.map((b) => b.name)).toEqual(['Web team', 'Release'])
    expect(renamed.open).toBe('team')
  })

  it('opens the standard one after the open one was removed', () => {
    expect(withoutBoard(some, 'team')).toEqual({ open: STANDARD, list: [board('release', 'Release')] })
    expect(withoutBoard(some, 'release').open).toBe('team')
  })
})

describe('the id of a new dashboard', () => {
  it('comes from its name', () => {
    expect(boardIdFor(some, 'Olá, São Paulo!')).toBe('ola-sao-paulo')
  })

  it('is one the server accepts, whatever the name', () => {
    for (const name of ['日本', '---', 'x'.repeat(60), '  A  '])
      expect(boardIdFor(some, name)).toMatch(/^[a-z0-9][a-z0-9_-]{0,47}$/)
  })

  it('is never taken', () => {
    expect(boardIdFor(some, 'Team')).toBe('team-2')
    expect(boardIdFor(some, 'Default')).toBe('default-2')
  })
})
