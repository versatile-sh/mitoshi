import { describe, expect, it } from 'vite-plus/test'
import type { Range } from '../lib/match'
import type { PaletteItem } from './Palette'
import { isFar, piecesOf, rowsOf } from './paletteRows'

const item = (id: string, group?: string): PaletteItem => ({
  id,
  label: id,
  icon: 'home',
  ...(group === undefined ? {} : { group }),
})

const places = (items: PaletteItem[]) =>
  Object.fromEntries(rowsOf(items).rows.map((r) => [r.item.id, [r.index, r.heads]]))

const order = (ids: string[]) => rowsOf(ids.map((id) => item(id))).rows.map((r) => r.item.id)

const keys = (now: Range[], was: Range[]) => piecesOf('check', now, was).map((p) => p.key)

const lines = (text: string, now: Range[], was: Range[]) =>
  piecesOf(text, now, was).map((p) => [p.text, p.line])

describe('rowsOf', () => {
  it('says how many results and headings stand above each result and each heading', () => {
    const items = [item('b', 'Recent'), item('a', 'Recent'), item('c', 'Pages')]
    expect(places(items)).toEqual({ a: [1, 1], b: [0, 1], c: [2, 2] })
    expect(rowsOf(items).heads).toEqual([
      { text: 'Recent', index: 0, heads: 0 },
      { text: 'Pages', index: 2, heads: 1 },
    ])
  })

  it('lists the elements in the same order whatever the ranking', () => {
    expect(order(['c', 'a', 'b'])).toEqual(order(['b', 'c', 'a']))
  })

  it('is empty without results', () => {
    expect(rowsOf([])).toEqual({ rows: [], heads: [] })
  })
})

describe('isFar', () => {
  it('tells a match that a narrow row would cut off from one it shows', () => {
    expect(isFar([])).toBe(false)
    expect(isFar([[0, 40]])).toBe(false)
    expect(
      isFar([
        [0, 2],
        [31, 36],
      ]),
    ).toBe(true)
  })
})

describe('piecesOf', () => {
  it('lets the line grow only under the letters just typed', () => {
    expect(lines('A check', [[2, 3]], [])).toEqual([
      ['A ', 'none'],
      ['c', 'grows'],
      ['heck', 'none'],
    ])
    expect(lines('A check', [[2, 4]], [[2, 3]])).toEqual([
      ['A ', 'none'],
      ['c', 'kept'],
      ['h', 'grows'],
      ['eck', 'none'],
    ])
  })

  it('lets it shrink under a letter taken back', () => {
    expect(lines('check', [[0, 2]], [[0, 3]])).toEqual([
      ['ch', 'kept'],
      ['e', 'shrinks'],
      ['ck', 'none'],
    ])
  })

  it('gives each word its own line, and moves one to a better place', () => {
    expect(
      lines(
        'cold check',
        [
          [0, 4],
          [5, 7],
        ],
        [[0, 4]],
      ),
    ).toEqual([
      ['cold', 'kept'],
      [' ', 'none'],
      ['ch', 'grows'],
      ['eck', 'none'],
    ])
    expect(lines('cold check', [[5, 7]], [[0, 1]])).toEqual([
      ['c', 'shrinks'],
      ['old ', 'none'],
      ['ch', 'grows'],
      ['eck', 'none'],
    ])
  })

  it('names each piece by its place and its line, so that a line is animated once', () => {
    expect(keys([[0, 2]], [[0, 1]])).toEqual(['kept:0', 'grows:1', 'none:2'])
    expect(keys([[0, 3]], [[0, 2]])).toEqual(['kept:0', 'grows:2', 'none:3'])
  })

  it('leaves a text without a match whole', () => {
    expect(lines('check', [], [])).toEqual([['check', 'none']])
  })
})
