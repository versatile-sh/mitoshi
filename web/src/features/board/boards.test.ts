import { describe, expect, it } from 'vite-plus/test'
import type { Node } from '../../lib/board'
import {
  afterSave,
  boardIdFor,
  freeName,
  nameProblem,
  readBoards,
  withBoard,
  withoutBoard,
  type Boards,
} from './boards'
import { cleanName, MAX_NAME, STANDARD } from './open'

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

describe('saving a dashboard', () => {
  const usual: Node = { id: 'wait-1', panel: 'wait', size: 1 }

  it('keeps it under its id and opens it', () => {
    expect(afterSave(some, board('release', 'Releases'), usual)).toEqual({
      open: 'release',
      list: [board('team', 'Team'), board('release', 'Releases')],
    })
  })

  it('keeps the standard one only while it differs from what everybody gets', () => {
    const own = afterSave(some, { id: STANDARD, name: 'Default', root }, usual)
    expect(own.list.map((b) => b.id)).toEqual(['team', 'release', STANDARD])
    expect(afterSave(own, { id: STANDARD, name: 'Default', root: usual }, usual)).toEqual({
      open: STANDARD,
      list: some.list,
    })
  })
})

describe('the name of a new dashboard', () => {
  it('is free: the name itself, or with a number behind it', () => {
    expect(freeName(some.list, 'Costs')).toBe('Costs')
    expect(freeName([...some.list, { name: 'team 2' }], 'Team')).toBe('Team 3')
  })

  it('is one line, and never longer than a name may be', () => {
    const long = `Copy of ${'very '.repeat(20)}long`
    expect(cleanName('  Costs\tof\n the team ')).toBe('Costs of the team')
    expect(cleanName('Costs\u202E of\u2066 the team\u200F')).toBe('Costs of the team')
    expect(cleanName(long).length).toBeLessThanOrEqual(MAX_NAME)
    expect(freeName([{ name: cleanName(long) }], long)).toMatch(/ 2$/)
    expect(freeName([{ name: cleanName(long) }], long).length).toBeLessThanOrEqual(MAX_NAME)
  })
})

describe('a typed name', () => {
  it('is refused while it is empty or that of another dashboard', () => {
    expect(nameProblem(some.list, '  ')).toBe('Give it a name')
    expect(nameProblem(some.list, ' team ')).toBe('Another dashboard has this name')
    expect(nameProblem(some.list, 'Team 2')).toBeUndefined()
  })
})

describe('the id of a new dashboard', () => {
  const taken = some.list.map((b) => b.id)

  it('comes from its name', () => {
    expect(boardIdFor(taken, 'Olá, São Paulo!')).toBe('ola-sao-paulo')
  })

  it('is one the server accepts, whatever the name', () => {
    for (const name of ['日本', '---', 'x'.repeat(60), '  A  '])
      expect(boardIdFor(taken, name)).toMatch(/^[a-z0-9][a-z0-9_-]{0,47}$/)
  })

  it('is never taken', () => {
    expect(boardIdFor(taken, 'Team')).toBe('team-2')
    expect(boardIdFor(taken, 'Default')).toBe('default-2')
  })
})
