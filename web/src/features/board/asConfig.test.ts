import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vite-plus/test'
import type { Dir, Node, Pane } from '../../lib/board'
import { configOf } from './asConfig'

const pane = (panel: string, size: number, more: Partial<Pane> = {}): Pane => ({
  id: panel,
  panel,
  size,
  ...more,
})
const split = (dir: Dir, size: number, ...parts: Node[]): Node => ({ dir, size, parts })

const linesIn = (yaml: string): string[] => yaml.split('\n').slice(2, -1)

const idsIn = (yaml: string): string[] => [...yaml.matchAll(/\bid: ([^,]+)/g)].map((m) => m[1] ?? '')

describe('a board as configuration', () => {
  it('is what the test of the server reads', () => {
    const board = split(
      'column',
      1,
      {
        ...split(
          'row',
          0.16,
          pane('failure-rate', 0.25),
          pane('wait', 0.25),
          pane('cost', 0.5, { repo: 'acme/web' }),
        ),
        tall: true,
      },
      split(
        'row',
        0.84,
        pane('attention', 0.5),
        split(
          'column',
          0.5,
          pane('slowest', 0.4),
          split(
            'row',
            0.6,
            pane('open-prs', 0.5, { id: 'on', repo: '7-seas/shop' }),
            pane('acme:costs', 0.5, { id: 'costs' }),
          ),
        ),
      ),
    )
    expect(configOf(board)).toBe(readFileSync(join(import.meta.dirname, 'board.sample.yaml'), 'utf8'))
  })

  it('has no height for a board of one row', () => {
    expect(configOf(pane('cost', 1))).toBe('dashboard:\n  panels:\n    - { id: cost, type: cost }\n')
  })

  it('has no height for figures, which are as high as they need, until somebody gives them one', () => {
    const list = pane('attention', 0.7)
    expect(linesIn(configOf(split('column', 1, pane('cost', 0.3), list)))).toEqual([
      '    - { id: cost, type: cost }',
      '    - { id: attention, type: attention }',
    ])
    expect(linesIn(configOf(split('column', 1, pane('cost', 0.3, { tall: true }), list)))).toEqual([
      '    - { id: cost, type: cost, height: 30 }',
      '    - { id: attention, type: attention, height: 70 }',
    ])
  })

  it('calls a panel by its type, and only the second of a kind by a number', () => {
    const board = split(
      'row',
      1,
      pane('cost', 0.25, { id: 'cost-1' }),
      pane('cost', 0.25, { id: 'cost-7' }),
      pane('acme:costs', 0.25, { id: 'acme-costs-2' }),
      pane('wait', 0.25, { id: 'queue-1' }),
    )
    expect(idsIn(configOf(board))).toEqual(['cost', 'cost-2', 'acme-costs', 'queue-1'])
  })

  it('gives every panel an id of its own that a configuration may have', () => {
    const long = 'a'.repeat(47)
    const ids = idsIn(
      configOf(
        split(
          'row',
          1,
          pane('cost', 0.25, { id: `${long}b` }),
          pane('cost', 0.25, { id: `${long}c` }),
          pane('cost', 0.25, { id: `${long}d` }),
          pane('cost', 0.25),
        ),
      ),
    )
    expect(new Set(ids).size).toBe(4)
    for (const id of ids) expect(id).toMatch(/^[a-z0-9][a-z0-9_-]{0,39}$/)
  })
})
