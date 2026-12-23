import { describe, expect, it } from 'vite-plus/test'
import { queryOf } from '../../app/address'
import { MAX_DEPTH, MAX_PANES, panesOf, type Dir, type Node, type Pane } from '../../lib/board'
import { panels } from './catalog'
import { boardOfCode, codeOf } from './layoutCode'
import { asLinked, boardPlace } from './open'
import { usualBoard } from './usual'

const pane = (panel: string, size: number, more: Partial<Pane> = {}): Pane => ({
  id: `${panel}-1`,
  panel,
  size,
  ...more,
})
const split = (dir: Dir, parts: Node[], size = 1): Node => ({ dir, size, parts })

const mixed = split('row', [
  pane('attention', 0.6, { repo: 'acme/web.shop' }),
  split('column', [pane('cost', 0.25, { folded: true }), pane('wait', 0.75)], 0.4),
])

const panelsOf = (n: Node | null) => panesOf(n).map((p) => p.panel)

const many = (count: number): string => `r${count}${'*10*cost'.repeat(count)}`
const deep = (depth: number): string => `${'r2*500*cost*500*c2*500*wait*500*'.repeat(depth / 2)}cost`

const isRefused = (codes: readonly string[]): void => {
  expect(codes.filter((code) => boardOfCode(code) !== null)).toEqual([])
}

describe('the word for a board in an address', () => {
  it('says how the board is split, the size of each part and what stands there', () => {
    expect(codeOf(mixed)).toBe('r2*600*attention*_*acme*web.shop*400*c2*f250*cost*750*wait')
  })

  it('marks a height that somebody gave to figures', () => {
    const higher = split('column', [
      { ...pane('cost', 0.3), tall: true },
      { ...split('row', [pane('wait', 0.5), pane('duration', 0.5)], 0.3), tall: true },
      pane('attention', 0.4),
    ])
    expect(codeOf(higher)).toBe('c3*t300*cost*t300*r2*500*wait*500*duration*400*attention')
    expect(boardOfCode(codeOf(higher))).toEqual(higher)
  })

  it('gives the same board back', () => {
    expect(boardOfCode(codeOf(mixed))).toEqual(mixed)
    expect(panelsOf(boardOfCode(codeOf(usualBoard)))).toEqual(panelsOf(usualBoard))
    expect(boardOfCode('cost')).toEqual(pane('cost', 1))
  })

  it('needs no part of it written in another way, so that it stays short in the address', () => {
    const place = boardPlace(asLinked({ layout: codeOf(mixed), name: 'Costs' }))
    expect(place).toBe(`/?tab=dashboard&layout=${codeOf(mixed)}&title=Costs`)
    expect(boardOfCode(queryOf(place).get('layout') ?? '')).toEqual(mixed)
  })

  it('tells two of the same panel apart', () => {
    expect(panesOf(boardOfCode('r2*500*cost*500*cost')).map((p) => p.id)).toEqual(['cost-1', 'cost-2'])
  })

  it('holds as many panels as a board, however small the last ones are', () => {
    const wide = split(
      'row',
      Array.from({ length: MAX_PANES }, (_, i) => pane('cost', i === 0 ? 0.99 : 0.0001)),
    )
    expect(panesOf(boardOfCode(codeOf(wide)))).toHaveLength(MAX_PANES)
  })

  it('could not be mistaken for the name of a panel', () => {
    expect(Object.keys(panels).filter((id) => /^[cr]\d+$/.test(id) || id.includes('*'))).toEqual([])
  })
})

describe('a word that is not the one that was sent', () => {
  it('is no board when something of it is missing or too much', () => {
    isRefused(['', '***', 'r2*500*cost', 'r2*500*cost*500', 'r2*500*cost*500*wait*_*acme'])
    isRefused(['r2*500*cost*500*wait*300', 'cost*wait', 'r1*1000*cost'])
  })

  it('is no board when a size, a panel or a repository cannot be', () => {
    isRefused(['0', '1001', '-5', 'wide', '1e3', 'tf500', 't', ''].map((size) => `r2*${size}*cost*500*wait`))
    isRefused(['<b>', '../cost', 'Cost', 'a:b:c', 'c'.repeat(80)].map((panel) => `r2*500*cost*500*${panel}`))
    isRefused(['a b*c', '*web', 'acme*', 'acme*<b>', 'acme*web/x'].map((repo) => `cost*_*${repo}`))
  })

  it('is no board when it asks for more than a board may hold', () => {
    expect(boardOfCode(many(MAX_PANES))).not.toBeNull()
    isRefused([many(MAX_PANES + 1), many(99)])
    expect(boardOfCode(deep(MAX_DEPTH))).not.toBeNull()
    isRefused([deep(MAX_DEPTH + 2), deep(180), `cost*_*acme*${'w'.repeat(7000)}`])
  })
})
