import { describe, expect, it } from 'vite-plus/test'
import { atEdge, type Pane } from '../../lib/board'
import { readKept } from './kept'

const pane = (id: string): Pane => ({ id, panel: 'cost', size: 1 })
const root = atEdge(pane('a'), 'right', pane('b'), 0.25)

describe('what the browser remembers of the dashboards', () => {
  it('is how each was arranged', () => {
    const kept = { costs: { of: 'x', root }, default: { of: 'y', root: pane('a') } }
    expect(readKept(JSON.parse(JSON.stringify(kept)))).toEqual(kept)
  })

  it('is read from the first version, which knew the standard one only', () => {
    expect(readKept({ of: 'x', root })).toEqual({ default: { of: 'x', root } })
  })

  it('leaves out what cannot be read', () => {
    expect(readKept(null)).toEqual({})
    expect(readKept('board')).toEqual({})
    expect(readKept({ a: { of: 'x', root: 'none' }, b: { root } })).toEqual({})
  })
})
