import { describe, expect, it } from 'vite-plus/test'
import type { Wire } from './layout'
import { chainPath, wirePaths } from './wires'

const wire = (from: string, to: string): Wire => ({
  id: `${from}>${to}`,
  path: `M${from}${to}`,
  from: new Set(from.split('+')),
  to,
})

const wires = [wire('a', 'b'), wire('a', 'c'), wire('b+c', 'd'), wire('d', 'e')]

describe('the links of the canvas', () => {
  it('are one path for each way they look, each link in one of them', () => {
    const paths = wirePaths(wires, new Set(['e']), new Set(['a', 'c', 'd', 'e']))
    expect(paths).toEqual({ plain: 'Mab', crit: 'MacMb+cd', live: 'Mde' })
  })

  it('are all plain in a run without a longest path', () => {
    expect(wirePaths(wires, new Set(), new Set())).toEqual({ plain: 'MabMacMb+cdMde', crit: '', live: '' })
  })

  it('light up only between two boxes of the chain', () => {
    expect(chainPath(wires, new Set(['a', 'b', 'd']))).toBe('MabMb+cd')
    expect(chainPath(wires, new Set(['c']))).toBe('')
  })
})
