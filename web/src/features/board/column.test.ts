import { describe, expect, it } from 'vite-plus/test'
import { boardOf, folded, type Node } from '../../lib/board'
import { isFigure } from './catalog'
import { columnOf } from './column'

const boardWith = (...panels: string[]): Node => {
  const root = boardOf(
    panels.map((panel, i) => ({ id: `${panel}-${i}`, panel, span: 12 })),
    isFigure,
  )
  if (!root) throw new Error('no panels')
  return root
}

describe('a board in one column', () => {
  it('puts two figures beside each other and every other panel in a row of its own', () => {
    expect(columnOf(boardWith('cost', 'wait', 'attention', 'slowest'))).toEqual({
      alone: new Set(),
      rows: 3,
    })
  })

  it('gives a figure that is left over the whole row, so no hole stands beside it', () => {
    expect(columnOf(boardWith('cost', 'wait', 'duration', 'attention', 'cost'))).toEqual({
      alone: new Set(['duration-2', 'cost-4']),
      rows: 4,
    })
  })

  it('gives a minimised figure a row of its own', () => {
    const root = folded(boardWith('cost', 'wait', 'attention'), 'cost-0', true)
    expect(columnOf(root)).toEqual({ alone: new Set(['wait-1']), rows: 3 })
  })
})
